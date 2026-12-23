package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	for _, path := range []string{"/keys/jwt", "/db-key/password"} {
		if err := createKey(path); err != nil {
			log.Fatal(err)
		}
	}
	if err := hashPassword("/run/secrets/auth_password", "/keys/auth-hash"); err != nil {
		log.Fatal(err)
	}
}

func hashPassword(source, target string) error {
	password, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if len(password) == 0 {
		return errors.New("set AUTH_PASSWORD in .env")
	}
	current, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bcrypt.CompareHashAndPassword(current, password) == nil {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return os.WriteFile(target, hash, 0600)
}

func createKey(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if info.Size() == 0 {
			return fmt.Errorf("empty secret file %s", path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0444)
	if err != nil {
		return err
	}
	_, err = file.WriteString(rand.Text() + rand.Text())
	return errors.Join(err, file.Close())
}
