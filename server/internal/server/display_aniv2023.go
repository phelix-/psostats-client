package server

import (
	"log"

	"github.com/gofiber/fiber/v3"
	"github.com/phelix-/psostats/v2/pkg/model"
	"github.com/phelix-/psostats/v2/pkg/psoclasses"
	"github.com/phelix-/psostats/v2/server/internal/db"
)

func (s *Server) Anniv2023RecordsPage(c fiber.Ctx) error {
	ctx := c.Context()
	overallCounters, questCounters := s.getCounters(2023, s.anniversaryNamesInOrder, ctx)
	records, err := db.GetQuestRecords(db.Anniv2023RecordsTable, s.dynamoClient, ctx)
	if err != nil {
		log.Printf("get recent games %v", err)
		c.Status(500)
		return err
	}
	recordHistory, err := db.GetQuestRecords(db.Anniv2023RecordHistory, s.dynamoClient, ctx)
	sortedRecordHistory := s.sortRecordHistory(recordHistory, s.anniversaryNamesInOrder)
	sortedRecs := sortAnnivGames(records)
	recordModel := struct {
		Year            int
		AnnivNumber     int
		QuestNames      []string
		QuestShortNames []string
		TopLaps         []AnniversaryTimes
		OverallCounter  QuestCounters
		QuestCounters   map[string]QuestCounters
		Records         map[string]map[string]model.FormattedGame
		Classes         []psoclasses.PsoClass
		SectionIds      []string
		RecordHistory   map[string][]RecordHistoryPoint
	}{
		Year:        2023,
		AnnivNumber: 8,
		QuestNames:  s.anniversaryNamesInOrder,
		QuestShortNames: []string{"Forest",
			"Caves",
			"Mines",
			"Ruins",
			"Temple",
			"Space",
			"CCA",
			"Seabed",
			"Tower",
			"Crater",
			"Desert"},
		TopLaps:        s.getTopLaps("a2023", s.anniversaryNamesInOrder, ctx),
		OverallCounter: overallCounters,
		QuestCounters:  questCounters,
		Records:        sortedRecs,
		Classes:        psoclasses.GetAll(),
		SectionIds: []string{
			"Viridia",
			"Greenill",
			"Skyly",
			"Bluefull",
			"Purplenum",
			"Pinkal",
			"Redria",
			"Oran",
			"Yellowboze",
			"Whitill",
		},
		RecordHistory: sortedRecordHistory,
	}

	err = s.anniversary2022Template.ExecuteTemplate(c.Response().BodyWriter(), "index", recordModel)
	c.Response().Header.Set("Content-Type", "text/html; charset=UTF-8")
	return err
}

func (s *Server) Anniv2025RecordsPage(c fiber.Ctx) error {
	const year = 2025
	ctx := c.Context()
	overallCounters, questCounters := s.getCounters(year, s.anniversaryNamesInOrder, ctx)
	records, err := db.GetQuestRecords(db.Anniv2025RecordsTable, s.dynamoClient, ctx)
	if err != nil {
		log.Printf("get recent games %v", err)
		c.Status(500)
		return err
	}
	recordHistory, err := db.GetQuestRecords(db.Anniv2025RecordHistory, s.dynamoClient, ctx)
	sortedRecordHistory := s.sortRecordHistory(recordHistory, s.anniversaryNamesInOrder)
	sortedRecs := sortAnnivGames(records)
	recordModel := struct {
		Year            int
		AnnivNumber     int
		QuestNames      []string
		QuestShortNames []string
		TopLaps         []AnniversaryTimes
		OverallCounter  QuestCounters
		QuestCounters   map[string]QuestCounters
		Records         map[string]map[string]model.FormattedGame
		Classes         []psoclasses.PsoClass
		SectionIds      []string
		RecordHistory   map[string][]RecordHistoryPoint
	}{
		Year:        year,
		AnnivNumber: 10,
		QuestNames:  s.anniversaryNamesInOrder,
		QuestShortNames: []string{"Forest",
			"Caves",
			"Mines",
			"Ruins",
			"Temple",
			"Space",
			"CCA",
			"Seabed",
			"Tower",
			"Crater",
			"Desert"},
		TopLaps:        s.getTopLaps("a2025", s.anniversaryNamesInOrder, ctx),
		OverallCounter: overallCounters,
		QuestCounters:  questCounters,
		Records:        sortedRecs,
		Classes:        psoclasses.GetAll(),
		SectionIds: []string{
			"Viridia",
			"Greenill",
			"Skyly",
			"Bluefull",
			"Purplenum",
			"Pinkal",
			"Redria",
			"Oran",
			"Yellowboze",
			"Whitill",
		},
		RecordHistory: sortedRecordHistory,
	}

	err = s.anniversary2022Template.ExecuteTemplate(c.Response().BodyWriter(), "index", recordModel)
	c.Response().Header.Set("Content-Type", "text/html; charset=UTF-8")
	return err
}

func (s *Server) Anniv2026RecordsPage(c fiber.Ctx) error {
	const year = 2026
	overallCounters, questCounters := s.getCounters(year, s.anniversaryNamesInOrder2026, c.Context())
	records, err := db.GetQuestRecords(db.Anniv2026RecordsTable, s.dynamoClient, c.Context())
	if err != nil {
		log.Printf("get recent games %v", err)
		c.Status(500)
		return err
	}
	recordHistory, err := db.GetQuestRecords(db.Anniv2026RecordHistory, s.dynamoClient, c.Context())
	sortedRecordHistory := s.sortRecordHistory(recordHistory, s.anniversaryNamesInOrder2026)
	sortedRecs := sortAnnivGames(records)
	recordModel := struct {
		Year            int
		AnnivNumber     int
		QuestNames      []string
		QuestShortNames []string
		TopLaps         []AnniversaryTimes
		OverallCounter  QuestCounters
		QuestCounters   map[string]QuestCounters
		Records         map[string]map[string]model.FormattedGame
		Classes         []psoclasses.PsoClass
		SectionIds      []string
		RecordHistory   map[string][]RecordHistoryPoint
	}{
		Year:        year,
		AnnivNumber: 11,
		QuestNames:  s.anniversaryNamesInOrder2026,
		QuestShortNames: []string{"Forest",
			"Caves",
			"Mines",
			"Ruins",
			"Temple",
			"Space",
			"CCA",
			"Seabed",
			"Tower",
			"Crater",
			"Desert",
			"AA1",
			"AA2"},
		TopLaps:        s.getTopLaps("a2026", s.anniversaryNamesInOrder2026, c.Context()),
		OverallCounter: overallCounters,
		QuestCounters:  questCounters,
		Records:        sortedRecs,
		Classes:        psoclasses.GetAll(),
		SectionIds: []string{
			"Viridia",
			"Greenill",
			"Skyly",
			"Bluefull",
			"Purplenum",
			"Pinkal",
			"Redria",
			"Oran",
			"Yellowboze",
			"Whitill",
		},
		RecordHistory: sortedRecordHistory,
	}

	err = s.anniversary2022Template.ExecuteTemplate(c.Response().BodyWriter(), "index", recordModel)
	c.Response().Header.Set("Content-Type", "text/html; charset=UTF-8")
	return err
}
