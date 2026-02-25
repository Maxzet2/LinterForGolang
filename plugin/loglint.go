package main

import (
	"github.com/maxim/sobes-selectel-loglint/analyzer"
	"golang.org/x/tools/go/analysis"
)

func New(conf any) ([]*analysis.Analyzer, error) {
	an, err := analyzer.NewFromConfig(conf)
	if err != nil {
		return nil, err
	}
	return []*analysis.Analyzer{an}, nil
}
