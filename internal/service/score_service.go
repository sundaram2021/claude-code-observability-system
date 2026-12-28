package service

import (
	"errors"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

var ErrInvalidScore = errors.New("score name and traceId are required")

// ScoreService coordinates evaluation scores and trace attachments.
type ScoreService struct {
	scoreRepo repository.ScoreRepository
}

// NewScoreService uses the same retained turns as the trace endpoints.
func NewScoreService(scoreRepo repository.ScoreRepository) *ScoreService {
	return &ScoreService{scoreRepo: scoreRepo}
}

// RecordScore validates, saves, and links an evaluation score to its trace.
func (s *ScoreService) RecordScore(score *domain.Score) error {
	if score == nil || score.TraceID == "" || score.Name == "" {
		return ErrInvalidScore
	}
	if score.ID == "" {
		score.ID = generateID("score_")
	}

	return s.scoreRepo.SaveScore(score)
}

// GetTraceScores retrieves scores for a specific trace.
func (s *ScoreService) GetTraceScores(traceID string) ([]*domain.Score, error) {
	return s.scoreRepo.GetScores(traceID)
}

// ListScores returns all evaluation scores.
func (s *ScoreService) ListScores() ([]*domain.Score, error) {
	return s.scoreRepo.ListAllScores()
}
