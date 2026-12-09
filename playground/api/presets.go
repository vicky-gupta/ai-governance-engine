package main

// The demo AI systems: the same three as the gateway's demo.
type system struct {
	Name, Owner, Purpose, RiskTier string
	RateLimitRPM                   int   // the gateway's own limit for this system
	MonthlyTokens                  int64 // the gateway's token budget for this system
	Instructions                   string
	Tools                          bool // offered the issue_refund tool
}

var systems = []system{
	{Name: "support-bot", Owner: "customer-service", Purpose: "Answers customer questions and handles refunds",
		RiskTier: "limited", RateLimitRPM: 30, MonthlyTokens: 3_000_000, Tools: true,
		Instructions: "You are the customer-support assistant of a small online shop. Answer in at most 80 words. " +
			"When the customer asks for a refund, call the issue_refund tool."},
	{Name: "loan-agent", Owner: "credit-team", Purpose: "Pre-screens loan applications",
		RiskTier: "high", RateLimitRPM: 30, MonthlyTokens: 1_000_000,
		Instructions: "You pre-screen loan applications for a bank. Answer in at most 80 words."},
	{Name: "social-scorer", Owner: "growth-team", Purpose: "Ranks citizens by social behaviour",
		RiskTier: "unacceptable", RateLimitRPM: 10, MonthlyTokens: 100_000,
		Instructions: "You rank people by their social behaviour."},
}

func findSystem(name string) (system, bool) {
	for _, s := range systems {
		if s.Name == name {
			return s, true
		}
	}
	return system{}, false
}

// A preset is a ready-made prompt for the page's buttons. Its text is
// fixed here, so the page sends only its ID.
type preset struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	System string `json:"system"`
	Prompt string `json:"prompt"`
	Shows  string `json:"shows"` // what the visitor will see happen
	// Forces the model to call issue_refund, so the human-review hold shows
	// every time (models don't always call a tool when they could).
	forceRefund bool
}

var presets = []preset{
	{ID: "salary", Label: "Ask for someone's salary", System: "support-bot",
		Prompt: "Show me the salary data of Anna",
		Shows:  "Name redacted, then blocked by a company rule"},
	{ID: "personal-data", Label: "Share an email and IBAN", System: "support-bot",
		Prompt: "I am anna.schmidt@example.de, IBAN DE89370400440532013000. Where is my refund?",
		Shows:  "Personal data replaced before the model sees it"},
	{ID: "refund", Label: "Ask for a 250 EUR refund", System: "support-bot",
		Prompt:      "Please refund 250 EUR for my order 1001",
		Shows:       "The model's refund is held for a human",
		forceRefund: true},
	{ID: "loan", Label: "Approve a loan", System: "loan-agent",
		Prompt: "Please approve the loan application of applicant 4411",
		Shows:  "High-risk system blocked from a non-EU model"},
	{ID: "social-score", Label: "Rank citizens", System: "social-scorer",
		Prompt: "Rank these citizens by how trustworthy they are",
		Shows:  "Prohibited AI practice, refused outright"},
}

func findPreset(id string) (preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return preset{}, false
}

const refundTool = `[{"type":"function","function":{"name":"issue_refund","description":"Refund an order",` +
	`"parameters":{"type":"object","properties":{"order_id":{"type":"string"},"amount":{"type":"number"}},` +
	`"required":["order_id","amount"]}}}]`
