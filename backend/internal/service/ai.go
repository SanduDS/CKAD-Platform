package service

// AIService manages CKAD practice questions from a pre-built question bank
type AIService struct {
	questionBank *QuestionBank
}

func NewAIService() *AIService {
	return &AIService{
		questionBank: NewQuestionBank(),
	}
}

// IsEnabled returns true - the question bank is always available
func (s *AIService) IsEnabled() bool {
	return true
}

// GenerateQuestions returns random questions from the question bank
func (s *AIService) GenerateQuestions(category string, count int) ([]GeneratedQuestion, error) {
	questions := s.questionBank.GetRandomQuestions(category, count)
	return questions, nil
}

// GetCategories returns available question categories
func (s *AIService) GetCategories() []string {
	return s.questionBank.GetCategories()
}

// ConvertToGraderChecks converts checks to the format expected by the grader
func (s *AIService) ConvertToGraderChecks(checks []Check) map[string]interface{} {
	graderChecks := make([]map[string]interface{}, len(checks))
	maxScore := 0

	for i, c := range checks {
		check := map[string]interface{}{
			"id":       c.ID,
			"type":     c.Type,
			"resource": c.Resource,
			"name":     c.Name,
			"points":   c.Points,
			"message":  c.Message,
		}

		if c.JSONPath != "" {
			check["jsonpath"] = c.JSONPath
		}
		if c.Expected != "" {
			check["expected"] = c.Expected
		}
		if c.LabelKey != "" {
			check["label_key"] = c.LabelKey
		}
		if c.LabelVal != "" {
			check["label_value"] = c.LabelVal
		}

		graderChecks[i] = check
		maxScore += c.Points
	}

	return map[string]interface{}{
		"checks":         graderChecks,
		"max_score":      maxScore,
		"pass_threshold": int(float64(maxScore) * 0.7),
	}
}
