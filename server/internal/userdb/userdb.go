package userdb

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const (
	PlayersTable          = "players"
	PlayersByDiscordTable = "players_by_discord"
)

type User struct {
	Id          string `json:"id" dynamodbav:"Id"`
	Password    string `json:"password" dynamodbav:"Password"`
	DiscordName string `json:"discord_name" dynamodbav:"DiscordName"`
	DiscordId   string `json:"discord_id" dynamodbav:"DiscordId"`
	Admin       bool   `json:"admin" dynamodbav:"Admin"`
}

type UserDb interface {
	GetUser(ctx context.Context, userName string) (*User, error)
	GetUserByDiscordId(ctx context.Context, discordId string) (*User, error)
	CreateUser(ctx context.Context, user User) error
}

type DynamoUserDb struct {
	dynamoClient *dynamodb.Client
}

func DynamoInstance(dynamoClient *dynamodb.Client) DynamoUserDb {
	return DynamoUserDb{dynamoClient: dynamoClient}
}

func (d DynamoUserDb) GetUser(ctx context.Context, userName string) (*User, error) {
	user := User{}
	primaryKey, err := attributevalue.Marshal(userName)
	if err != nil {
		return nil, err
	}
	getItem := dynamodb.GetItemInput{
		TableName: aws.String(PlayersTable),
		Key:       map[string]types.AttributeValue{"Id": primaryKey},
	}
	response, err := d.dynamoClient.GetItem(ctx, &getItem)
	if err != nil || response.Item == nil {
		return nil, err
	}

	err = attributevalue.UnmarshalMap(response.Item, &user)
	return &user, err
}

func (d DynamoUserDb) GetUserByDiscordId(ctx context.Context, discordId string) (*User, error) {
	user := User{}
	primaryKey := types.AttributeValueMemberS{Value: discordId}
	getItem := dynamodb.GetItemInput{
		TableName: aws.String(PlayersByDiscordTable),
		Key:       map[string]types.AttributeValue{"DiscordId": &primaryKey},
	}
	item, err := d.dynamoClient.GetItem(ctx, &getItem)
	if err != nil || item.Item == nil {
		return nil, err
	}

	err = attributevalue.UnmarshalMap(item.Item, &user)
	return &user, err
}

func (d DynamoUserDb) CreateUser(ctx context.Context, user User) error {
	marshalled, err := attributevalue.MarshalMap(user)
	if err != nil {
		return err
	}
	userInput := &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(PlayersTable),
	}
	_, err = d.dynamoClient.PutItem(ctx, userInput)
	if err != nil {
		return err
	}
	userByDiscord := &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(PlayersByDiscordTable),
	}
	_, err = d.dynamoClient.PutItem(ctx, userByDiscord)
	if err != nil {
		return err
	}

	return nil
}
