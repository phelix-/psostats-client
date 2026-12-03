package db_test

import (
	"context"
	"log"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/phelix-/psostats/v2/pkg/model"
	"github.com/phelix-/psostats/v2/server/internal/db"
)

func TestGetPlayerRecentGames(t *testing.T) {
	ctx := context.Background()

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion("us-west-2"),
		config.WithBaseEndpoint("http://localhost:8000"),
	)
	if err != nil {
		t.Fatalf("failed to load SDK configuration: %v", err)
	}

	dynamoClient := dynamodb.NewFromConfig(cfg)

	if err = CreateAllTables(ctx, dynamoClient); err != nil {
		t.Fatalf("failed to create DynamoDB tables: %v", err)
	}

	games, err := db.GetRecentGames(dynamoClient, ctx)
	if err != nil {
		t.Fatalf("failed to get recent games: %v", err)
	}
	for _, game := range games {
		log.Printf("%v - %v", game.Id, game.Quest)
	}

	questRun := createMockGame()
	id, err := db.WriteGameById(questRun, ctx, dynamoClient)
	if err != nil {
		t.Fatalf("failed to write game: %v", err)
	}

	returned, err := db.GetGame(id, 0, dynamoClient, ctx)
	if err != nil {
		t.Fatalf("failed to get game: %v", err)
	}
	if returned.QuestName != questRun.QuestName {
		t.Fatalf("Quest names didn't match: got %q, want %q", returned.QuestName, questRun.QuestName)
	}
}

func createMockGame() *model.QuestRun {
	startDate := time.Date(2021, time.April, 24, 15, 19, 0, 0, time.Local)
	questRun := model.QuestRun{
		Server:      "unseen",
		PlayerName:  "bvelix",
		PlayerClass: "HUcast",
		GuildCard:   "phelix",
		AllPlayers: []model.BasePlayerInfo{
			{Name: "bvelix", GuildCard: "42", Level: 200, Class: "HUcast"},
			{Name: "player2", GuildCard: "43", Level: 200, Class: "HUnewearl"},
		},
		Id:                  "",
		Difficulty:          "Ultimate",
		Episode:             1,
		QuestName:           "Sweep-up Operation #1",
		QuestComplete:       true,
		QuestStartTime:      startDate,
		QuestEndTime:        startDate.Add(time.Minute*5 + time.Second*20),
		QuestDuration:       (time.Minute*5 + time.Second*20).String(),
		DeathCount:          2,
		HP:                  nil,
		TP:                  nil,
		MesetaCharged:       nil,
		Room:                nil,
		IllegalShifta:       false,
		PbCategory:          false,
		ShiftaLvl:           nil,
		DebandLvl:           nil,
		Invincible:          nil,
		Events:              nil,
		Monsters:            nil,
		MonsterCount:        nil,
		MonstersKilledCount: nil,
		MonstersDead:        0,
		WeaponsUsed:         nil,
		FreezeTraps:         nil,
		FTUsed:              12,
		DTUsed:              3,
		CTUsed:              1,
		TPUsed:              0,
	}
	return &questRun
}

func CreateAllTables(ctx context.Context, dynamoClient *dynamodb.Client) error {
	result, err := dynamoClient.ListTables(ctx, &dynamodb.ListTablesInput{})
	if err != nil {
		return err
	}
	tables := make(map[string]bool)
	for _, tableName := range result.TableNames {
		tables[tableName] = true
	}
	if _, exists := tables["games_by_id"]; !exists {
		if err = CreateGamesById(ctx, dynamoClient); err != nil {
			return err
		}
	}
	if _, exists := tables["games_counter"]; !exists {
		if err = CreateGamesCounter(ctx, dynamoClient); err != nil {
			return err
		}
	}
	if _, exists := tables[db.RecentGamesByMonth]; !exists {
		if err = CreateRecentGamesByMonth(ctx, dynamoClient); err != nil {
			return err
		}
	}
	return nil
}

func CreateGamesById(ctx context.Context, dynamoClient *dynamodb.Client) error {
	createTableInput := &dynamodb.CreateTableInput{
		AttributeDefinitions: []dynamodbtypes.AttributeDefinition{
			{AttributeName: aws.String("Id"), AttributeType: dynamodbtypes.ScalarAttributeTypeS},
		},
		KeySchema: []dynamodbtypes.KeySchemaElement{
			{AttributeName: aws.String("Id"), KeyType: dynamodbtypes.KeyTypeHash},
		},
		TableName: aws.String("games_by_id"),
		ProvisionedThroughput: &dynamodbtypes.ProvisionedThroughput{
			ReadCapacityUnits:  aws.Int64(1),
			WriteCapacityUnits: aws.Int64(1),
		},
	}
	_, err := dynamoClient.CreateTable(ctx, createTableInput)
	return err
}

func CreateGamesCounter(ctx context.Context, dynamoClient *dynamodb.Client) error {
	createTableInput := &dynamodb.CreateTableInput{
		AttributeDefinitions: []dynamodbtypes.AttributeDefinition{
			{AttributeName: aws.String("key"), AttributeType: dynamodbtypes.ScalarAttributeTypeS},
		},
		KeySchema: []dynamodbtypes.KeySchemaElement{
			{AttributeName: aws.String("key"), KeyType: dynamodbtypes.KeyTypeHash},
		},
		TableName: aws.String("games_counter"),
		ProvisionedThroughput: &dynamodbtypes.ProvisionedThroughput{
			ReadCapacityUnits:  aws.Int64(1),
			WriteCapacityUnits: aws.Int64(1),
		},
	}
	_, err := dynamoClient.CreateTable(ctx, createTableInput)
	return err
}

func CreateRecentGamesByMonth(ctx context.Context, dynamoClient *dynamodb.Client) error {
	createTableInput := &dynamodb.CreateTableInput{
		AttributeDefinitions: []dynamodbtypes.AttributeDefinition{
			{AttributeName: aws.String("Month"), AttributeType: dynamodbtypes.ScalarAttributeTypeS},
			{AttributeName: aws.String("Id"), AttributeType: dynamodbtypes.ScalarAttributeTypeS},
		},
		KeySchema: []dynamodbtypes.KeySchemaElement{
			{AttributeName: aws.String("Month"), KeyType: dynamodbtypes.KeyTypeHash},
			{AttributeName: aws.String("Id"), KeyType: dynamodbtypes.KeyTypeRange},
		},
		TableName: aws.String(db.RecentGamesByMonth),
		ProvisionedThroughput: &dynamodbtypes.ProvisionedThroughput{
			ReadCapacityUnits:  aws.Int64(1),
			WriteCapacityUnits: aws.Int64(1),
		},
	}
	_, err := dynamoClient.CreateTable(ctx, createTableInput)
	return err
}
