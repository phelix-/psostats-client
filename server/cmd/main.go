package main

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/phelix-/psostats/v2/server/internal/server"
	"log"
	"os"
)

func main() {
	version := "1.0.0"

	log.Printf("Starting Up PSOStats Server %v", version)

	var awsConfig aws.Config
	var err error
	if _, set := os.LookupEnv("AWS_ACCESS_KEY_ID"); set {
		awsConfig, err = config.LoadDefaultConfig(context.TODO())
	} else {
		awsConfig, err = config.LoadDefaultConfig(context.TODO(),
			config.WithRegion("us-west-2"),
			config.WithBaseEndpoint("http://localhost:8000"))
	}
	if err != nil {
		log.Fatal(err)
	}
	dynamoClient := dynamodb.NewFromConfig(awsConfig)
	s := server.New(dynamoClient)
	s.Run()
}
