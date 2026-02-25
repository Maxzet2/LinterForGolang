package main

import (
	"github.com/maxim/sobes-selectel-loglint/analyzer"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(analyzer.New())
}
