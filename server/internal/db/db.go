package db

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/phelix-/psostats/v2/pkg/model"
	"github.com/phelix-/psostats/v2/pkg/psoclasses"
)

const (
	GamesByIdTable           = "games_by_id"
	QuestRecordsTable        = "quest_records"
	AnnivStats               = "anniv_stats"
	AnnivRecordHistory       = "anniv_record_history"
	Anniv2021RecordsTable    = "records_anniv_2021"
	Anniv2023Stats           = "anniv_stats_2023"
	Anniv2023RecordHistory   = "anniv_record_history_2023"
	Anniv2023RecordsTable    = "anniv_records_2023"
	Anniv2025Stats           = "anniv_stats_2025"
	Anniv2025RecordHistory   = "anniv_record_history_2025"
	Anniv2025RecordsTable    = "anniv_records_2025"
	Anniv2026Stats           = "anniv_stats_2026"
	Anniv2026RecordHistory   = "anniv_record_history_2026"
	Anniv2026RecordsTable    = "anniv_records_2026"
	RecentGamesByPlayerTable = "recent_games_by_player_2"
	RecentGamesByMonth       = "recent_games_by_month_2"
	GameCountTable           = "games_counter"
	gameCountPrimaryKey      = "game_count"
	PlayerPbTable            = "player_pb"
	PlayerClassCount         = "player_class_count"
	PlayerQuestCount         = "player_quest_count"
	OverallQuestCount        = "overall_quest_count"
	QuestSeriesPbTable       = "quest_series_pb"
	QuestDataFramesTable     = "quest_data_frames"
)

type PsoStatsDb struct {
	dynamoClient *dynamodb.Client
}

func getCategoryFromQuest(questRun model.QuestRun) string {
	return getCategoryString(len(questRun.AllPlayers), questRun.PbCategory)
}

func getCategoryString(numPlayers int, pbCategory bool) string {
	category := fmt.Sprintf("%d", numPlayers)
	if pbCategory {
		category += "p"
	} else {
		category += "n"
	}
	return category
}

func WriteGameById(questRun *model.QuestRun, ctx context.Context, dynamoClient *dynamodb.Client) (string, error) {
	gameId, err := incrementAndGetGameId(dynamoClient, ctx)
	if err != nil {
		return "", err
	}
	questRun.Id = fmt.Sprintf("%d", gameId)
	_ = writeDataFrames(questRun, dynamoClient, ctx)
	questRun.DataFrames = make([]model.DataFrame, 0)
	gameGzip, err := Compress(questRun)
	if err != nil {
		return "", err
	}

	playerIndex := -1
	for i, player := range questRun.AllPlayers {
		if player.GuildCard == questRun.GuildCard {
			playerIndex = i + 1
		}
	}

	game := summaryFromQuestRun(*questRun)
	game.GameGzip = gameGzip
	switch playerIndex {
	case 1:
		game.P1Gzip = gameGzip
		game.P1HasStats = true
	case 2:
		game.P2Gzip = gameGzip
		game.P2HasStats = true
	case 3:
		game.P3Gzip = gameGzip
		game.P3HasStats = true
	case 4:
		game.P4Gzip = gameGzip
		game.P4HasStats = true
	}

	marshalled, err := attributevalue.MarshalMap(game)
	if err != nil {
		return "", err
	}
	delete(marshalled, "FormattedDate")
	delete(marshalled, "FormattedTime")
	delete(marshalled, "QuestAndCategory")
	input2 := &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(GamesByIdTable),
	}
	_, err = dynamoClient.PutItem(ctx, input2)
	if err != nil {
		return "", err
	}
	err = incrementOverallQuestCount(game.Episode, game.Quest, dynamoClient, ctx)
	if err != nil {
		return "", err
	}
	err = writeRecentGame(game, dynamoClient, ctx)
	return game.Id, err
}

func getPlayerIndex(questRun model.QuestRun) (int, error) {
	playerIndex := -1
	for i, player := range questRun.AllPlayers {
		if player.GuildCard == questRun.GuildCard {
			playerIndex = i + 1
		}
	}
	if playerIndex <= 0 || playerIndex > 4 {
		return -1, errors.New(fmt.Sprintf("player index was out of bounds: %d", playerIndex))
	}
	return playerIndex, nil
}

type QuestDataFrameItem struct {
	QuestAndPlayerId     string
	CompressedDataFrames []byte
}

func writeDataFrames(questRun *model.QuestRun, db *dynamodb.Client, ctx context.Context) error {
	buffer := new(bytes.Buffer)
	writer := gzip.NewWriter(buffer)
	jsonQuestBytes, err := json.Marshal(questRun.DataFrames)
	if err != nil {
		return err
	}
	_, err = writer.Write(jsonQuestBytes)
	if err != nil {
		return err
	}
	err = writer.Flush()
	if err != nil {
		return err
	}
	index, _ := getPlayerIndex(*questRun)
	item := QuestDataFrameItem{
		QuestAndPlayerId:     fmt.Sprintf("%s_%d", questRun.Id, index),
		CompressedDataFrames: buffer.Bytes(),
	}
	marshalled, err := attributevalue.MarshalMap(item)
	if err != nil {
		return err
	}

	putItem := &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(QuestDataFramesTable),
	}
	_, err = db.PutItem(ctx, putItem)
	return err
}

func GetDataFrames(gameId string, gem int, db *dynamodb.Client, ctx context.Context) ([]model.DataFrame, error) {
	questDataFrameItem := QuestDataFrameItem{}
	questAndCategory := fmt.Sprintf("%s_%d", gameId, gem)
	primaryKey, err := attributevalue.Marshal(questAndCategory)
	if err != nil {
		return nil, err
	}
	getItem := dynamodb.GetItemInput{
		TableName: aws.String(QuestDataFramesTable),
		Key:       map[string]types.AttributeValue{"QuestAndPlayerId": primaryKey},
	}
	item, err := db.GetItem(ctx, &getItem)
	if err != nil || item.Item == nil {
		return nil, err
	}

	err = attributevalue.UnmarshalMap(item.Item, &questDataFrameItem)
	if err != nil {
		return nil, err
	}

	buffer := bytes.NewBuffer(questDataFrameItem.CompressedDataFrames)
	reader, err := gzip.NewReader(buffer)
	if err != nil {
		return nil, err
	}
	jsonBytes, err := io.ReadAll(reader)
	if err != io.ErrUnexpectedEOF {
		return nil, err
	}
	dataFrames := make([]model.DataFrame, 0)
	err = json.Unmarshal(jsonBytes, &dataFrames)
	return dataFrames, err
}

func AttachGameToId(questRun model.QuestRun, id string, dynamoClient *dynamodb.Client, ctx context.Context) error {
	_ = writeDataFrames(&questRun, dynamoClient, ctx)
	questRun.DataFrames = make([]model.DataFrame, 0)
	gameGzip, err := Compress(&questRun)
	if err != nil {
		return err
	}
	playerIndex, err := getPlayerIndex(questRun)
	if err != nil {
		return err
	}
	key := make(map[string]types.AttributeValue)
	idAttribute, err := attributevalue.Marshal(id)
	if err != nil {
		return err
	}
	key["Id"] = idAttribute
	gzipAttribute, err := attributevalue.Marshal(gameGzip)
	if err != nil {
		return err
	}
	values := make(map[string]types.AttributeValue)
	values[":g"] = gzipAttribute
	trueAttribute, err := attributevalue.Marshal(true)
	values[":h"] = trueAttribute

	putItemInput := dynamodb.UpdateItemInput{
		Key:                       key,
		UpdateExpression:          aws.String(fmt.Sprintf("SET P%dGzip = :g, P%dHasStats = :h", playerIndex, playerIndex)),
		ExpressionAttributeValues: values,
		TableName:                 aws.String(GamesByIdTable),
	}
	_, err = dynamoClient.UpdateItem(ctx, &putItemInput)
	if err != nil {
		return err
	}

	month := questRun.QuestStartTime.UTC().Format("01/2006")
	monthAttribute, err := attributevalue.Marshal(month)
	if err != nil {
		return err
	}
	idAttributeValue, err := attributevalue.Marshal(id)
	if err != nil {
		return err
	}
	byMonthKey := map[string]types.AttributeValue{
		"IdInt": idAttributeValue,
		"Month": monthAttribute,
	}
	values = map[string]types.AttributeValue{
		":h": trueAttribute,
	}

	putItemInput = dynamodb.UpdateItemInput{
		Key:                       byMonthKey,
		UpdateExpression:          aws.String(fmt.Sprintf("SET P%dHasStats = :h", playerIndex)),
		ExpressionAttributeValues: values,
		TableName:                 aws.String(RecentGamesByMonth),
	}
	_, err = dynamoClient.UpdateItem(ctx, &putItemInput)
	return err
}

func AddPovToRecord(tableName string, questRun model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) error {
	gameSummary := summaryFromQuestRun(questRun)
	playerIndex, err := getPlayerIndex(questRun)
	if err != nil {
		return err
	}
	questName, err := attributevalue.Marshal(gameSummary.Quest)
	if err != nil {
		return err
	}
	category, err := attributevalue.Marshal(gameSummary.Category)
	if err != nil {
		return err
	}
	key := map[string]types.AttributeValue{
		"Quest":    questName,
		"Category": category,
	}
	trueAttribute, err := attributevalue.Marshal(true)
	if err != nil {
		return err
	}
	values := map[string]types.AttributeValue{
		":h": trueAttribute,
	}

	updateItemInput := dynamodb.UpdateItemInput{
		Key:                       key,
		UpdateExpression:          aws.String(fmt.Sprintf("SET P%dHasStats = :h", playerIndex)),
		ExpressionAttributeValues: values,
		TableName:                 aws.String(tableName),
	}
	_, err = dynamoClient.UpdateItem(ctx, &updateItemInput)
	return err
}

func writeRecentGame(game model.Game, dynamoClient *dynamodb.Client, ctx context.Context) error {
	month := game.Timestamp.UTC().Format("01/2006")
	marshalled, err := attributevalue.MarshalMap(game)
	if err != nil {
		return err
	}
	delete(marshalled, "FormattedDate")
	delete(marshalled, "FormattedTime")
	delete(marshalled, "GameGzip")
	delete(marshalled, "P1Gzip")
	delete(marshalled, "P2Gzip")
	delete(marshalled, "P3Gzip")
	delete(marshalled, "P4Gzip")
	delete(marshalled, "QuestAndCategory")
	monthAttribute, err := attributevalue.Marshal(month)
	if err != nil {
		return err
	}
	marshalled["Month"] = monthAttribute
	input := &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(RecentGamesByMonth),
	}
	_, err = dynamoClient.PutItem(ctx, input)
	return err
}

func Compress(data any) ([]byte, error) {
	buffer := new(bytes.Buffer)
	writer := gzip.NewWriter(buffer)
	jsonQuestBytes, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	_, err = writer.Write(jsonQuestBytes)
	if err != nil {
		return nil, err
	}
	err = writer.Flush()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func writeRecord(tableName string, questRun *model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) (model.Game, error) {
	gameSummary := summaryFromQuestRun(*questRun)
	marshalledSummary, err := attributevalue.MarshalMap(gameSummary)
	delete(marshalledSummary, "GameGzip")
	delete(marshalledSummary, "P1Gzip")
	delete(marshalledSummary, "P2Gzip")
	delete(marshalledSummary, "P3Gzip")
	delete(marshalledSummary, "P4Gzip")
	delete(marshalledSummary, "FormattedDate")
	delete(marshalledSummary, "FormattedTime")
	if err != nil {
		return gameSummary, err
	}
	gamesByQuestInput := &dynamodb.PutItemInput{
		Item:      marshalledSummary,
		TableName: aws.String(tableName),
	}
	_, err = dynamoClient.PutItem(ctx, gamesByQuestInput)
	return gameSummary, err
}

func writeRecordHistory(tableName string, summary model.Game, dynamoClient *dynamodb.Client, ctx context.Context) error {
	marshalledSummary, err := attributevalue.MarshalMap(summary)
	delete(marshalledSummary, "GameGzip")
	delete(marshalledSummary, "P1Gzip")
	delete(marshalledSummary, "P2Gzip")
	delete(marshalledSummary, "P3Gzip")
	delete(marshalledSummary, "P4Gzip")
	delete(marshalledSummary, "FormattedDate")
	delete(marshalledSummary, "FormattedTime")
	if err != nil {
		return err
	}
	gamesByQuestInput := &dynamodb.PutItemInput{
		Item:      marshalledSummary,
		TableName: aws.String(tableName),
	}
	_, err = dynamoClient.PutItem(ctx, gamesByQuestInput)
	return err
}

func WriteGameByQuestRecord(questRun *model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) error {
	_, err := writeRecord(QuestRecordsTable, questRun, dynamoClient, ctx)
	return err
}

func WriteAnniv2026Record(questRun *model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) error {
	summary, err := writeRecord(Anniv2026RecordsTable, questRun, dynamoClient, ctx)
	writeRecordHistory(Anniv2026RecordHistory, summary, dynamoClient, ctx)
	return err
}

func getRecord(
	tableName string,
	quest string,
	numPlayers int,
	pbCategory bool,
	dynamoClient *dynamodb.Client,
	ctx context.Context,
) (*model.Game, error) {
	category := getCategoryString(numPlayers, pbCategory)
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Quest"), expression.Value(quest)).
			And(expression.KeyEqual(expression.Key("Category"), expression.Value(category)))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		TableName:                 aws.String(tableName),
	})
	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	if len(games) > 0 {
		return &games[0], nil
	} else {
		return nil, nil
	}
}

func GetQuestRecord(quest string, numPlayers int, pbCategory bool, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	return getRecord(QuestRecordsTable, quest, numPlayers, pbCategory, dynamoClient, ctx)
}

func GetAnniv2023Record(quest string, numPlayers int, pbCategory bool, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	return getRecord(Anniv2023RecordsTable, quest, numPlayers, pbCategory, dynamoClient, ctx)
}

func GetAnniv2025Record(quest string, numPlayers int, pbCategory bool, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	return getRecord(Anniv2025RecordsTable, quest, numPlayers, pbCategory, dynamoClient, ctx)
}

func GetAnniv2026Record(quest string, numPlayers int, pbCategory bool, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	return getRecord(Anniv2026RecordsTable, quest, numPlayers, pbCategory, dynamoClient, ctx)
}

func GetQuestRecords(tableName string, dynamoClient *dynamodb.Client, ctx context.Context) ([]model.Game, error) {
	scanInput := dynamodb.ScanInput{
		AttributesToGet: []string{"Id", "Category", "Episode", "Quest",
			"Time", "Player", "Timestamp", "PlayerNames", "PlayerClasses", "PlayerGcs",
			"P1HasStats", "P2HasStats", "P3HasStats", "P4HasStats", "Points"},
		Limit:     aws.Int32(1000),
		TableName: aws.String(tableName),
	}
	scan, err := dynamoClient.Scan(ctx, &scanInput)
	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(scan.Items, &games)
	return games, err
}

func GetPlayerPbs(player string, dynamoClient *dynamodb.Client, ctx context.Context) ([]model.Game, error) {
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(player))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		TableName:                 aws.String(PlayerPbTable),
	})
	if err != nil {
		return nil, err
	}

	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	return games, err
}

func GetPlayerRecentGames(player string, dynamoClient *dynamodb.Client, ctx context.Context, limit int32) ([]model.Game, error) {
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(player))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		ScanIndexForward:          aws.Bool(false),
		Limit:                     aws.Int32(limit),
		TableName:                 aws.String(RecentGamesByPlayerTable),
	})
	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	if len(result.Items) < int(limit) {
		oldGames, err := GetPlayerRecentGamesOld(player, dynamoClient, ctx)
		if err != nil {
			return nil, err
		}
		games = append(games, oldGames...)
	}
	sort.Slice(games, func(i, j int) bool { return games[i].Timestamp.After(games[j].Timestamp) })
	if len(games) > int(limit) {
		games = games[0:limit]
	}
	return games, err
}

func GetPlayerRecentGamesOld(player string, dynamoClient *dynamodb.Client, ctx context.Context) ([]model.Game, error) {
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(player))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		ScanIndexForward:          aws.Bool(false),
		TableName:                 aws.String("recent_games_by_player"),
	})
	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	sort.Slice(games, func(i, j int) bool { return games[i].Timestamp.After(games[j].Timestamp) })
	return games, err
}

type QuestSeriesPb struct {
	Series       string
	UserAndQuest string
	User         string
	QuestName    string
	Id           int
	Time         time.Duration
	Timestamp    time.Time
}

func questSeriesPbFromQuestRun(series string, questRun *model.QuestRun) *QuestSeriesPb {
	idInt, _ := strconv.Atoi(questRun.Id)
	duration, _ := time.ParseDuration(questRun.QuestDuration)
	pb := QuestSeriesPb{
		Series:       series,
		UserAndQuest: fmt.Sprintf("%s+%s", questRun.UserName, questRun.QuestName),
		User:         questRun.UserName,
		QuestName:    questRun.QuestName,
		Id:           idInt,
		Time:         duration,
		Timestamp:    questRun.QuestStartTime,
	}
	return &pb
}

func WriteQuestSeriesPb(series string, questRun *model.QuestRun, db *dynamodb.Client, ctx context.Context) error {
	pb := questSeriesPbFromQuestRun(series, questRun)
	marshalled, err := attributevalue.MarshalMap(pb)
	if err != nil {
		return err
	}
	_, err = db.PutItem(ctx, &dynamodb.PutItemInput{
		Item:      marshalled,
		TableName: aws.String(QuestSeriesPbTable),
	})
	return err
}

func GetQuestSeriesPbs(series string, db *dynamodb.Client, ctx context.Context) ([]QuestSeriesPb, error) {
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Series"), expression.Value(aws.String(series)))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := db.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		TableName:                 aws.String(QuestSeriesPbTable),
	})
	if err != nil {
		return nil, err
	}

	pbs := make([]QuestSeriesPb, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &pbs)
	return pbs, err
}

func GetQuestSeriesPb(series, user, quest string, db *dynamodb.Client, ctx context.Context) (*QuestSeriesPb, error) {
	userAndQuest := fmt.Sprintf("%s+%s", user, quest)
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("UserAndQuest"), expression.Value(userAndQuest)).
			And(expression.KeyEqual(expression.Key("Series"), expression.Value(series)))).
		Build()
	if err != nil {
		return nil, err
	}

	result, err := db.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		TableName:                 aws.String(QuestSeriesPbTable),
	})
	if err != nil {
		return nil, err
	}

	if len(result.Items) == 0 {
		return nil, nil
	} else {
		pb := QuestSeriesPb{}
		err = attributevalue.UnmarshalMap(result.Items[0], &pb)
		return &pb, err
	}
}

func WriteAnniversaryStats(questRun model.QuestRun, db *dynamodb.Client, ctx context.Context) {
	mesetaCharged := int64(questRun.MesetaCharged[len(questRun.MesetaCharged)-1])
	addAnniversaryCounter(questRun.QuestName, "MesetaCharged", mesetaCharged, db, ctx)
	addAnniversaryCounter(questRun.QuestName, fmt.Sprintf("MesetaCharged.%s", questRun.PlayerClass), mesetaCharged, db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Runs", 1, db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Moving", int64(questRun.TimeByState[2]+questRun.TimeByState[4]), db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Standing", int64(questRun.TimeByState[1]), db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Attacking", int64(questRun.TimeByState[5]+questRun.TimeByState[6]+questRun.TimeByState[7]), db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Casting", int64(questRun.TimeByState[8]), db, ctx)
	addAnniversaryCounter(questRun.QuestName, "Deaths", int64(questRun.DeathCount), db, ctx)
	addAnniversaryCounter(questRun.QuestName, fmt.Sprintf("ClassUse.%s", questRun.PlayerClass), 1, db, ctx)
	addAnniversaryCounter(questRun.QuestName, fmt.Sprintf("SID.%d", questRun.AllPlayers[0].SectionId), 1, db, ctx)
	addAnniversaryCounter(questRun.QuestName, fmt.Sprintf("Players.%d", len(questRun.AllPlayers)), 1, db, ctx)
	addAnniversaryCounter(questRun.QuestName, fmt.Sprintf("Shifta.%d", getShifta(questRun)), 1, db, ctx)
	addAnniversaryCounter(questRun.QuestName, questRun.SubmittedTime.Format("Day.060102"), 1, db, ctx)
}

func getShifta(questRun model.QuestRun) int {
	maxShifta := 0
	for _, player := range questRun.AllPlayers {
		if class, err := psoclasses.ForName(player.Class); err == nil {
			if class.MaxShifta > maxShifta {
				maxShifta = class.MaxShifta
			}
		}
	}
	return maxShifta
}

func addAnniversaryCounter(questName, counterName string, value int64, db *dynamodb.Client, ctx context.Context) {
	stringValue, err := attributevalue.Marshal(value)
	if err != nil {
		log.Printf("Error updating counter '%s '%s' %s", questName, counterName, err)
	}
	counterAttr, err := attributevalue.Marshal(counterName)
	if err != nil {
		log.Printf("Error updating counter '%s '%s' %s", questName, counterName, err)
	}
	questNameAttr, err := attributevalue.Marshal(questName)
	if err != nil {
		log.Printf("Error updating counter '%s '%s' %s", questName, counterName, err)
	}

	updateItemInput := dynamodb.UpdateItemInput{
		TableName:                 aws.String(Anniv2026Stats),
		Key:                       map[string]types.AttributeValue{"Key": questNameAttr, "Counter": counterAttr},
		UpdateExpression:          aws.String("ADD #count :val"),
		ExpressionAttributeNames:  map[string]string{"#count": "count"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":val": stringValue},
	}
	_, err = db.UpdateItem(ctx, &updateItemInput)
	if err != nil {
		log.Printf("Error updating counter '%s '%s' %s", questName, counterName, err)
	}
}

type AnniversaryCounter struct {
	Key     string
	Counter string
	Count   int64
}

func GetAnniversaryCounters(tableName string, db *dynamodb.Client, ctx context.Context) ([]AnniversaryCounter, error) {
	scanInput := dynamodb.ScanInput{
		AttributesToGet: []string{"Key", "Counter", "count"},
		Limit:           aws.Int32(1000),
		TableName:       aws.String(tableName),
	}
	scan, err := db.Scan(ctx, &scanInput)
	if err != nil {
		return nil, err
	}
	counters := make([]AnniversaryCounter, 0)
	err = attributevalue.UnmarshalListOfMaps(scan.Items, &counters)
	return counters, err
}

func GetPlayerPB(quest, player string, numPlayers int, pbCategory bool, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	category := getCategoryString(numPlayers, pbCategory)
	questAndCategory := fmt.Sprintf("%v+%v", quest, category)
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(player)).
			And(expression.KeyEqual(expression.Key("QuestAndCategory"), expression.Value(questAndCategory)))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		TableName:                 aws.String(PlayerPbTable),
	})
	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	if len(games) > 0 {
		return &games[0], nil
	} else {
		return nil, nil
	}
}

func WritePlayerPb(questRun *model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) error {
	gameSummary := summaryFromQuestRun(*questRun)
	marshalledSummary, err := attributevalue.MarshalMap(gameSummary)
	if err != nil {
		return err
	}
	delete(marshalledSummary, "GameGzip")
	delete(marshalledSummary, "P1Gzip")
	delete(marshalledSummary, "P2Gzip")
	delete(marshalledSummary, "P3Gzip")
	delete(marshalledSummary, "P4Gzip")
	delete(marshalledSummary, "FormattedDate")
	delete(marshalledSummary, "FormattedTime")
	gamesByQuestInput := &dynamodb.PutItemInput{
		Item:      marshalledSummary,
		TableName: aws.String(PlayerPbTable),
	}
	_, err = dynamoClient.PutItem(ctx, gamesByQuestInput)
	return err
}

func WriteGameByPlayer(questRun *model.QuestRun, dynamoClient *dynamodb.Client, ctx context.Context) error {
	gameSummary := summaryFromQuestRun(*questRun)
	marshalledSummary, err := attributevalue.MarshalMap(gameSummary)
	delete(marshalledSummary, "GameGzip")
	delete(marshalledSummary, "P1Gzip")
	delete(marshalledSummary, "P2Gzip")
	delete(marshalledSummary, "P3Gzip")
	delete(marshalledSummary, "P4Gzip")
	delete(marshalledSummary, "FormattedDate")
	delete(marshalledSummary, "FormattedTime")
	if err != nil {
		return err
	}
	gamesByQuestInput := &dynamodb.PutItemInput{
		Item:      marshalledSummary,
		TableName: aws.String(RecentGamesByPlayerTable),
	}
	_, err = dynamoClient.PutItem(ctx, gamesByQuestInput)
	if err != nil {
		return err
	}
	err = incrementPlayerQuestCount(questRun.UserName, int(questRun.Episode), questRun.QuestName, dynamoClient, ctx)
	if err != nil {
		return err
	}
	err = incrementPlayerClassCount(questRun.UserName, questRun.PlayerClass, dynamoClient, ctx)
	return err
}

func GetPlayerClassCounts(playerName string, dynamoClient *dynamodb.Client, ctx context.Context) (map[string]int, error) {
	expr, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(playerName))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		KeyConditionExpression:    expr.KeyCondition(),
		TableName:                 aws.String(PlayerClassCount),
	})
	if err != nil {
		return nil, err
	}

	classUsage := map[string]int{}
	for _, item := range result.Items {
		classAttr, ok := item["Class"].(*types.AttributeValueMemberS)
		if !ok {
			continue
		}
		countAttr, ok := item["count"].(*types.AttributeValueMemberN)
		if !ok {
			continue
		}

		atoi, err := strconv.Atoi(countAttr.Value)
		if err != nil {
			return nil, err
		}
		classUsage[classAttr.Value] = atoi
	}
	return classUsage, nil
}

func GetPlayerQuestCounts(playerName string, dynamoClient *dynamodb.Client, ctx context.Context) (map[string]int, error) {
	expr, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Player"), expression.Value(playerName))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		KeyConditionExpression:    expr.KeyCondition(),
		TableName:                 aws.String(PlayerQuestCount),
	})
	questsPlayed := map[string]int{}
	for _, item := range result.Items {
		class, ok := item["Quest"].(*types.AttributeValueMemberS)
		if !ok {
			continue
		}
		count, ok := item["count"].(*types.AttributeValueMemberN)
		if !ok {
			continue
		}
		atoi, err := strconv.Atoi(count.Value)
		if err != nil {
			return nil, err
		}
		questsPlayed[class.Value] = atoi
	}
	return questsPlayed, nil
}

func incrementPlayerQuestCount(playerName string, episode int, questName string, dynamoClient *dynamodb.Client, ctx context.Context) error {
	oneValue, err := attributevalue.Marshal(1)
	if err != nil {
		return err
	}
	playerNameAttr, err := attributevalue.Marshal(playerName)
	if err != nil {
		return err
	}
	questNameAttr, err := attributevalue.Marshal(fmt.Sprintf("%d_%v", episode, questName))
	if err != nil {
		return err
	}
	updateItemInput := dynamodb.UpdateItemInput{
		TableName:                 aws.String(PlayerQuestCount),
		Key:                       map[string]types.AttributeValue{"Player": playerNameAttr, "Quest": questNameAttr},
		UpdateExpression:          aws.String("ADD #count :val"),
		ExpressionAttributeNames:  map[string]string{"#count": "count"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":val": oneValue},
	}
	_, err = dynamoClient.UpdateItem(ctx, &updateItemInput)
	return err
}

func incrementPlayerClassCount(playerName string, className string, dynamoClient *dynamodb.Client, ctx context.Context) error {
	oneValue, err := attributevalue.Marshal(1)
	if err != nil {
		return err
	}
	playerNameAttr, err := attributevalue.Marshal(playerName)
	if err != nil {
		return err
	}
	classNameAttr, err := attributevalue.Marshal(className)
	if err != nil {
		return err
	}
	updateItemInput := dynamodb.UpdateItemInput{
		TableName:                 aws.String(PlayerClassCount),
		Key:                       map[string]types.AttributeValue{"Player": playerNameAttr, "Class": classNameAttr},
		UpdateExpression:          aws.String("ADD #count :val"),
		ExpressionAttributeNames:  map[string]string{"#count": "count"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":val": oneValue},
	}
	_, err = dynamoClient.UpdateItem(ctx, &updateItemInput)
	return err
}

func incrementOverallQuestCount(episode int, questName string, dynamoClient *dynamodb.Client, ctx context.Context) error {
	oneValue, err := attributevalue.Marshal(1)
	if err != nil {
		return err
	}
	questNameAttr, err := attributevalue.Marshal(fmt.Sprintf("%d_%v", episode, questName))
	if err != nil {
		return err
	}
	updateItemInput := dynamodb.UpdateItemInput{
		TableName:                 aws.String(OverallQuestCount),
		Key:                       map[string]types.AttributeValue{"Quest": questNameAttr},
		UpdateExpression:          aws.String("ADD #count :val"),
		ExpressionAttributeNames:  map[string]string{"#count": "count"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":val": oneValue},
	}
	_, err = dynamoClient.UpdateItem(ctx, &updateItemInput)
	return err
}

func summaryFromQuestRun(questRun model.QuestRun) model.Game {
	category := getCategoryFromQuest(questRun)
	duration, err := time.ParseDuration(questRun.QuestDuration)
	if err != nil {
		log.Printf("Failed parsing duration gameId %v", questRun.Id)
	}
	questAndCategory := fmt.Sprintf("%v+%v", questRun.QuestName, category)
	playerNames := make([]string, 4)
	playerClasses := make([]string, 4)
	playerGcs := make([]string, 4)
	for i, basePlayerInfo := range questRun.AllPlayers {
		playerNames[i] = basePlayerInfo.Name
		playerClasses[i] = basePlayerInfo.Class
		playerGcs[i] = basePlayerInfo.GuildCard
	}
	playerIndex, _ := getPlayerIndex(questRun)
	idInt, _ := strconv.Atoi(questRun.Id)
	return model.Game{
		Id:               questRun.Id,
		IdInt:            idInt,
		Player:           questRun.UserName,
		PlayerNames:      playerNames,
		PlayerClasses:    playerClasses,
		PlayerGcs:        playerGcs,
		P1HasStats:       playerIndex == 1,
		P2HasStats:       playerIndex == 2,
		P3HasStats:       playerIndex == 3,
		P4HasStats:       playerIndex == 4,
		Category:         category,
		Quest:            questRun.QuestName,
		QuestAndCategory: questAndCategory,
		Time:             duration,
		Timestamp:        questRun.QuestStartTime,
		Episode:          int(questRun.Episode),
		Points:           int(questRun.Points),
	}
}

func incrementAndGetGameId(dynamoClient *dynamodb.Client, ctx context.Context) (int, error) {
	value, err := attributevalue.Marshal(1)
	if err != nil {
		return -1, err
	}
	primaryKey, err := attributevalue.Marshal(gameCountPrimaryKey)
	if err != nil {
		return -1, err
	}
	updateItemInput := dynamodb.UpdateItemInput{
		TableName:                 aws.String(GameCountTable),
		Key:                       map[string]types.AttributeValue{"key": primaryKey},
		UpdateExpression:          aws.String("ADD #count :val"),
		ExpressionAttributeNames:  map[string]string{"#count": "count"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":val": value},
		ReturnValues:              types.ReturnValueUpdatedNew,
	}
	item, err := dynamoClient.UpdateItem(ctx, &updateItemInput)
	if err != nil {
		return -1, err
	}
	gameIdString := item.Attributes["count"].(*types.AttributeValueMemberN)
	gameId, err := strconv.Atoi(gameIdString.Value)
	if err != nil {
		return -1, err
	}
	log.Printf("gameId: %v", gameId)
	return gameId, nil
}

func GetRecentGames(dynamoClient *dynamodb.Client, ctx context.Context) ([]model.Game, error) {
	thisMonth := time.Now().UTC().Format("01/2006")
	lastMonth := time.Now().UTC().AddDate(0, -1, 0).Format("01/2006")
	games, err := GetGamesForMonth(thisMonth, 30, dynamoClient, ctx)
	if err != nil {
		return nil, err
	}
	if len(games) < 30 {
		lastMonthGames, err := GetGamesForMonth(lastMonth, 30, dynamoClient, ctx)
		if err != nil {
			return nil, err
		}
		games = append(games, lastMonthGames...)
	}

	sort.Slice(games, func(i, j int) bool { return games[i].Timestamp.After(games[j].Timestamp) })
	if len(games) > 30 {
		games = games[0:30]
	}
	return games, err
}

func GetGamesForMonth(month string, limit int, dynamoClient *dynamodb.Client, ctx context.Context) ([]model.Game, error) {
	requestExpression, err := expression.NewBuilder().
		WithKeyCondition(expression.KeyEqual(expression.Key("Month"), expression.Value(month))).
		Build()
	if err != nil {
		return nil, err
	}
	result, err := dynamoClient.Query(ctx, &dynamodb.QueryInput{
		ExpressionAttributeNames:  requestExpression.Names(),
		ExpressionAttributeValues: requestExpression.Values(),
		KeyConditionExpression:    requestExpression.KeyCondition(),
		ScanIndexForward:          aws.Bool(false),
		Limit:                     aws.Int32(int32(limit)),
		TableName:                 aws.String(RecentGamesByMonth),
	})

	if err != nil {
		return nil, err
	}
	games := make([]model.Game, 0)
	err = attributevalue.UnmarshalListOfMaps(result.Items, &games)
	return games, err
}

func GetFullGame(gameId string, dynamoClient *dynamodb.Client, ctx context.Context) (*model.Game, error) {
	game := model.Game{}
	primaryKey, err := attributevalue.Marshal(gameId)
	if err != nil {
		return nil, err
	}
	getItem := dynamodb.GetItemInput{
		TableName: aws.String(GamesByIdTable),
		Key:       map[string]types.AttributeValue{"Id": primaryKey},
	}
	item, err := dynamoClient.GetItem(ctx, &getItem)
	if err != nil || item.Item == nil {
		return nil, err
	}

	err = attributevalue.UnmarshalMap(item.Item, &game)
	return &game, err
}

func GetGame(gameId string, gem int, dynamoClient *dynamodb.Client, ctx context.Context) (*model.QuestRun, error) {
	questRun := model.QuestRun{}
	game := model.Game{}
	primaryKey, err := attributevalue.Marshal(gameId)
	if err != nil {
		return nil, err
	}
	getItem := dynamodb.GetItemInput{
		TableName: aws.String(GamesByIdTable),
		Key:       map[string]types.AttributeValue{"Id": primaryKey},
	}
	item, err := dynamoClient.GetItem(ctx, &getItem)
	if err != nil || item.Item == nil {
		return nil, err
	}

	err = attributevalue.UnmarshalMap(item.Item, &game)
	if err != nil {
		return nil, err
	}

	gameGzip := getGameGzip(&game, gem)

	buffer := bytes.NewBuffer(gameGzip)
	reader, err := gzip.NewReader(buffer)
	if err != nil {
		return nil, err
	}
	jsonBytes, err := io.ReadAll(reader)
	if err != io.ErrUnexpectedEOF {
		return nil, err
	}
	err = json.Unmarshal(jsonBytes, &questRun)
	if err != nil {
		return nil, err
	}

	if len(questRun.DataFrames) == 0 {
		playerIndex, _ := getPlayerIndex(questRun)
		dataFrames, err := GetDataFrames(questRun.Id, playerIndex, dynamoClient, ctx)
		if err != nil {
			return nil, err
		}
		questRun.DataFrames = dataFrames
	}

	return &questRun, err
}

func getGameGzip(game *model.Game, gem int) []byte {
	var gameGzip []byte
	if game != nil {
		switch gem + 1 {
		case 1:
			gameGzip = game.P1Gzip
		case 2:
			gameGzip = game.P2Gzip
		case 3:
			gameGzip = game.P3Gzip
		case 4:
			gameGzip = game.P4Gzip
		}
	}
	if gameGzip == nil {
		gameGzip = game.GameGzip
	}

	return gameGzip
}
