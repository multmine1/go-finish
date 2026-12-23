package main

import (
	"bufio"
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	if !in.Scan() || len(in.Bytes()) == 0 {
		fmt.Fprintln(os.Stderr, "password required")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword(in.Bytes(), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(hash))
}
