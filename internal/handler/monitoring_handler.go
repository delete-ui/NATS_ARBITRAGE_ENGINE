package handler

import (
	"github.com/delete-ui/NATS_TIRE_LIBRARY/shared/types"
	"github.com/delete-ui/NATS_TIRE_LIBRARY/shared/utils"
	"go.uber.org/zap"
)

type MonitoringHandler struct {
	publisher types.Publisher
	logger    *utils.Logger
}

func NewMonitoringHandler(publisher types.Publisher, logger *utils.Logger) *MonitoringHandler {
	return &MonitoringHandler{
		publisher: publisher,
		logger:    logger,
	}
}

func (h *MonitoringHandler) HandleMatchMonitoring(event types.MatchMonitoringEvent) error {

	monitoring := event.Payload

	h.logger.Debug("received monitoring data",
		zap.Int("correlation_id", monitoring.CorrelationID),
		zap.Strings("teams", monitoring.TeamNames),
		zap.Int("bookmakers", len(monitoring.BookmakerBundle)))

	forks := h.findForks(monitoring)

	for _, fork := range forks {
		if err := h.publisher.PublishForkFound(fork); err != nil {
			h.logger.Error("failed to publish fork",
				zap.Error(err),
				zap.Int("correlation_id", fork.CorrelationID))
		} else {
			h.logger.Info("✅ FORK FOUND AND PUBLISHED",
				zap.Int("correlation_id", fork.CorrelationID),
				zap.Strings("teams", fork.TeamNames))
		}
	}

	return nil

}

func (h *MonitoringHandler) findForks(monitoring types.MatchMonitoring) []types.Fork {

	var forks []types.Fork

	bookmakers := make([]types.Bookmaker, 0, len(monitoring.BookmakerBundle))
	for bm := range monitoring.BookmakerBundle {
		bookmakers = append(bookmakers, bm)
	}

	for i := 0; i < len(bookmakers); i++ {
		for j := i + 1; j < len(bookmakers); j++ {
			bm1 := bookmakers[i]
			bm2 := bookmakers[j]

			bets1 := monitoring.Bets[bm1]
			bets2 := monitoring.Bets[bm2]

			pairForks := h.findForksBetweenBookmakers(
				monitoring,
				bm1, bm2,
				bets1, bets2,
			)
			forks = append(forks, pairForks...)
		}
	}
	return forks
}

func (h *MonitoringHandler) findForksBetweenBookmakers(
	monitoring types.MatchMonitoring,
	bm1, bm2 types.Bookmaker,
	bets1, bets2 []types.Bet,
) []types.Fork {
	var forks []types.Fork

	for _, bet1 := range bets1 {
		for _, bet2 := range bets2 {
			if bet1.BetMarket != bet2.BetMarket {
				continue
			}

			if bet1.BetMarket != types.MarketPainting {
				if bet1.TargetBet != bet2.TargetBet {
					continue
				}
			} else {
				if !h.isSimilarPainting(bet1.TargetBet, bet2.TargetBet) {
					continue
				}
			}

			if fork := h.checkArbitrage(
				monitoring,
				bm1, bm2,
				bet1, bet2,
				"OVER", "UNDER",
			); fork != nil {
				forks = append(forks, *fork)
			}

			if fork := h.checkArbitrage(
				monitoring,
				bm1, bm2,
				bet1, bet2,
				"UNDER", "OVER",
			); fork != nil {
				forks = append(forks, *fork)
			}
		}
	}

	return forks
}

func (h *MonitoringHandler) isSimilarPainting(target1, target2 string) bool {
	if target1 == target2 {
		return true
	}

	distance := h.levenshteinDistance(target1, target2)

	maxLen := len(target1)
	if len(target2) > maxLen {
		maxLen = len(target2)
	}

	similarity := 1.0 - float64(distance)/float64(maxLen)
	return similarity >= 0.8
}

func (h *MonitoringHandler) levenshteinDistance(s1, s2 string) int {
	if len(s1) == 0 {
		return len(s2)
	}
	if len(s2) == 0 {
		return len(s1)
	}

	matrix := make([][]int, len(s1)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(s2)+1)
		matrix[i][0] = i
	}
	for j := range matrix[0] {
		matrix[0][j] = j
	}

	for i := 1; i <= len(s1); i++ {
		for j := 1; j <= len(s2); j++ {
			cost := 0
			if s1[i-1] != s2[j-1] {
				cost = 1
			}
			matrix[i][j] = min(
				matrix[i-1][j]+1,
				matrix[i][j-1]+1,
				matrix[i-1][j-1]+cost,
			)
		}
	}

	return matrix[len(s1)][len(s2)]
}

func min(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

func (h *MonitoringHandler) checkArbitrage(
	monitoring types.MatchMonitoring,
	bm1, bm2 types.Bookmaker,
	bet1, bet2 types.Bet,
	outcome1, outcome2 string,
) *types.Fork {

	var odds1, odds2 float64

	if outcome1 == "OVER" {
		odds1 = bet1.More
	} else {
		odds1 = bet1.Less
	}

	if outcome2 == "OVER" {
		odds2 = bet2.More
	} else {
		odds2 = bet2.Less
	}

	if odds1 <= 1 || odds2 <= 1 {
		return nil
	}

	inverseSum := 1/odds1 + 1/odds2

	if inverseSum < 1 {
		profitPercent := (1/inverseSum - 1) * 100

		bookmakerBundle := make(map[types.Bookmaker]string)
		bookmakerBundle[bm1] = monitoring.BookmakerBundle[bm1]
		bookmakerBundle[bm2] = monitoring.BookmakerBundle[bm2]

		h.logger.Debug("arbitrage found",
			zap.String("market", string(bet1.BetMarket)),
			zap.String("target", bet1.TargetBet),
			zap.String("bm1", string(bm1)),
			zap.String("bm2", string(bm2)),
			zap.Float64("odds1", odds1),
			zap.Float64("odds2", odds2),
			zap.String("outcome1", outcome1),
			zap.String("outcome2", outcome2),
			zap.Float64("profit", profitPercent))

		return &types.Fork{
			CorrelationID:   monitoring.CorrelationID,
			TeamNames:       monitoring.TeamNames,
			BookmakerBundle: bookmakerBundle,
		}
	}

	return nil
}

func (h *MonitoringHandler) HandleMatchBundleFound(event types.MatchBundleEvent) error {
	return nil
}

func (h *MonitoringHandler) HandleForkFound(event types.ForkFoundEvent) error {
	return nil
}
