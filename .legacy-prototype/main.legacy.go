package main

import (
	"context"
	"log"
	"os"

	"github.com/GhandyP/adk-go-enterprise-cookbook/internal/adkhelper"
)

func main() {
	if err := adkhelper.Run(
		context.Background(),
		os.Args[1:],
		"case_63_risk_fraud_detection",
		"A text-only starting point for risk and fraud detection.",
		"Review transaction features supplied by the user for risk signals. Explain evidence and uncertainty, distinguish rules from hypotheses, and do not claim to run a fraud model or block a transaction.",
	); err != nil {
		log.Fatal(err)
	}
}
