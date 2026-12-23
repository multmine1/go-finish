import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess as sp
import tempfile
import time
from urllib import request


def check(value, message):
    if not value:
        raise RuntimeError(message)


def wait_for(log, proc, name):
    until = time.monotonic() + 6
    while time.monotonic() < until:
        for line in log.read_text().splitlines():
            if line.endswith('}'):
                event = json.loads(line)
                if event.get('msg') == name:
                    return event
        check(proc.poll() is None, 'API exited before ' + name)
        time.sleep(0.01)
    raise RuntimeError("no event " + name)


def scenario(folder, env, force):
    env = dict(env, SHUTDOWN_TIMEOUT='350ms' if force else '4s',
               RECEIPT_DELAY='6s' if force else '400ms')
    log = folder / 'server.jsonl'
    with log.open('w') as stream:
        proc = sp.Popen([str(folder / 'api')], env=env, stdout=stream, stderr=sp.PIPE)
    try:
        addr = wait_for(log, proc, 'listening')['http']
        host, port = addr.split(':')
        credentials = {'login': env['AUTH_LOGIN'], 'password': password}
        login = request.Request('http://'+addr+'/api/v1/auth/login', json.dumps(credentials).encode(),
                                {'Content-Type': 'application/json'})
        with request.urlopen(login, timeout=4) as response:
            token = json.load(response)['access_token']
        body = b'{"items":[{"name":"Keyboard","price":500,"quantity":2}]}'
        with socket.create_connection((host, int(port)), timeout=5) as conn:
            headers = ('POST /api/v1/orders HTTP/1.1\r\nHost: '+addr+
                       '\r\nAuthorization: Bearer '+token+
                       '\r\nContent-Type: application/json\r\nExpect: 100-continue'+
                       '\r\nContent-Length: '+str(len(body))+'\r\n\r\n')
            conn.sendall(headers.encode())
            data = b''
            while b'\r\n\r\n' not in data:
                chunk = conn.recv(512)
                check(chunk, 'empty 100 Continue')
                data += chunk
            check(data.startswith(b'HTTP/1.1 100'), 'server did not start reading body')
            print('POST accepted · 100 Continue')
            if not force:
                proc.send_signal(signal.SIGTERM)
                wait_for(log, proc, 'shutdown started')
                print('SIGTERM while request body is outstanding')
            conn.sendall(body)
            response = http.client.HTTPResponse(conn)
            response.begin()
            order = json.load(response)
            check(response.status == 201 and order['total_price'] == 1000, 'request interrupted')
            print('HTTP 201 · id', order['id'], '· total', order['total_price'])
        if force:
            wait_for(log, proc, 'receipt started')
            proc.send_signal(signal.SIGINT)
            print('SIGINT during receipt · 350ms budget')
        proc.communicate(timeout=8)
        events = [json.loads(line) for line in log.read_text().splitlines()]
        names = [e['msg'] for e in events]
        expected = 'receipt cancelled' if force else 'receipt ready'
        check(proc.returncode == int(force), 'unexpected exit status')
        check(names.index('shutdown started') < names.index('transports stopped') <
              names.index('workers stopped') < names.index('database closed'), 'shutdown order')
        check(names.index(expected) < names.index('workers stopped'), 'worker not joined')
        for event in events:
            if event['msg'] == expected:
                check(event.get('order_id') == order['id'] and event.get('worker_id'), 'wrong job')
            if event['msg'] not in ('http', 'listening'):
                print(json.dumps(event, ensure_ascii=False))
        print('OK · exit', proc.returncode, '·', expected)
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()


if __name__ == '__main__':
    os.chdir(Path(__file__).resolve().parents[1])
    check('TEST_DATABASE_URL' in os.environ, 'run scripts/test-db.sh python3 scripts/lifecycle.py')
    password = secrets.token_hex(16)
    hashed = sp.check_output(['go','run','./app/cmd/hash'], input=password.encode()).decode().strip()
    env = dict(os.environ, DATABASE_URL=os.environ['TEST_DATABASE_URL'], JWT_SECRET=secrets.token_hex(32),
               AUTH_LOGIN='test', AUTH_PASSWORD_HASH=hashed, HTTP_ADDR='127.0.0.1:0', GRPC_ADDR='127.0.0.1:0',
               RECEIPT_ADDR='', QUEUE_SIZE='1', WORKERS='1', JWT_TTL='2m', DB_TIMEOUT='3s')
    with tempfile.TemporaryDirectory() as temp:
        sp.run(['go', 'build', '-o', temp + '/api', './app'], check=True)
        sp.run(['go', 'run', './app/cmd/migrate', 'up'], env=env, check=True)
        scenario(Path(temp), env, False)
        scenario(Path(temp), env, True)
