package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"os"
)

func main() {
	for _, path := range []string{"/keys/jwt", "/db-key/password"} {
		if err := createKey(path); err != nil {
			log.Fatal(err)
		}
	}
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
