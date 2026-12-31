//go:build ekuma

package main

import (
	"context"
	"fmt"
	"github.com/hajimehoshi/ekuma"
	"os"
)

func main() {
	source := "1+1"
	if len(os.Args) > 1 {
		source = os.Args[1]
	}
	var vm ekuma.VM
	s, err := vm.ParseScript("size", source)
	if err != nil {
		panic(err)
	}
	v, err := s.Evaluate(context.Background())
	if err != nil {
		panic(err)
	}
	fmt.Println(v.String())
}
