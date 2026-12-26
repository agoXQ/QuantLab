package server

import job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"

// Only called after the sealed preview and its immutable job are verified.
func recordProjection(c *job.Config) { c.Evidence = c.ProjectEvidence() }
