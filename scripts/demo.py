import argparse
import json
import os
import subprocess
import time
from urllib import request, error
from urllib.parse import urlparse

parser = argparse.ArgumentParser()
parser.add_argument('--url', default='http://127.0.0.1:8082')
parser.add_argument('--restart', action='store_true', help='restart the compose api container')
parser.add_argument('--grpc', action='store_true')
parser.add_argument('--shop', action='store_true')
parser.add_argument('--grpc-addr', default='127.0.0.1:9092')
args = parser.parse_args()
if urlparse(args.url).hostname not in ('localhost','127.0.0.1','::1') or urlparse(args.url).scheme != 'http':
    parser.error('use the local HTTP demo server')
if not args.grpc_addr.startswith(('127.0.0.1:', 'localhost:', '[::1]:')):
    parser.error('use the local gRPC demo server')
token = ''
orders = '/api/v1/orders'

def check(condition, message):
    if not condition:
        raise RuntimeError(message)

def call(method, path, body=None, want=200):
    data = json.dumps(body).encode() if body is not None else None
    headers = {'Content-Type': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    req = request.Request(args.url + path, data=data, method=method, headers=headers)
    try:
        response = request.urlopen(req, timeout=10)
    except error.HTTPError as ex:
        response = ex
    with response:
        result = json.load(response)
        print(method, path, response.status, response.headers.get('X-Request-ID', ''), flush=True)
        check(response.status == want, f'expected {want}')
        if want >= 400:
            check(set(result) == {'error','code'}, 'error format')
        return result

check(call('GET', '/health') == {'status':'ok'}, 'health')
with request.urlopen(args.url + '/swagger/doc.json',timeout=5) as doc:
    paths = json.load(doc)['paths']
    check(orders+'/{id}/history' in paths, 'Swagger')
    if args.shop:
        check('/api/v1/cart/checkout' in paths, 'Swagger for gateway')
call('GET', orders, want=401)
credentials = {'login':os.getenv('AUTH_LOGIN','student'), 'password':os.getenv('DEMO_PASSWORD','workshop-2026')}
token = call('POST', '/api/v1/auth/login', credentials)['access_token']
if args.shop:
    catalog = call('GET','/api/v1/catalog')
    check(len(catalog)>0, 'catalog')
    check(call('GET','/api/v1/cart')==[], 'demo requires an empty cart')
    call('PUT','/api/v1/cart', {'sku':'keyboard','quantity':2})
    check(len(call('GET','/api/v1/cart'))==1, 'cart')
    created = call('POST','/api/v1/cart/checkout', want=201)
    check(call('GET','/api/v1/cart')==[], 'cart after checkout')
    call('POST','/api/v1/cart/checkout', want=409)
else:
    created = call('POST',orders,{'items':[{'name':'Keyboard','quantity':2,'price':500}]},201)
check(created['status']=='new' and created['total_price']==1000,'initial order')
path=orders+'/'+str(created['id'])
check(call('GET',path)==created, 'single order')
check(created in call('GET',orders), 'list')
processing=call('PATCH',path+'/status',{'status':'processing'})
history=call('GET',path+'/history')
check([x['status'] for x in history]==['new','processing'],'history')
print('Before restart check ·', created['id'], processing['items'], processing['total_price'], [x['status'] for x in history], flush=True)
if args.restart:
    subprocess.run(['docker','compose','restart','api'],check=True)
    for _ in range(60):
        try:
            if call('GET','/health')['status']=='ok':
                break
        except (OSError,ValueError):
            time.sleep(.25)
    else:
        raise RuntimeError('API not ready')
check(call('GET',path)==processing and call('GET',path+'/history')==history,'persistence')
print('Same ID, items, time, total, status and history confirmed', flush=True)
call('PATCH',path+'/status',{'status':'completed'})
call('PATCH',path+'/status',{'status':'cancelled'},409)
check([x['status'] for x in call('GET',path+'/history')]==['new','processing','completed'],'conflict')
call('POST',orders,{'items':[]},400)
call('GET',orders+'/999999999',want=404)
if args.grpc:
    subprocess.run(['go','run','./app/cmd/grpc-client','-addr',args.grpc_addr,'-id',str(created['id'])],env=dict(os.environ,TOKEN=token),check=True)
    subprocess.run(['go','run','./app/cmd/grpc-client','-addr',args.grpc_addr,'-demo'],env=dict(os.environ,TOKEN=token),check=True)
print('OK · order',created['id'],'· total 1000 · new → processing → completed')
