package alerts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// AlertSeverity defines alert severity levels
type AlertSeverity string

const (
	SeverityInfo     AlertSeverity = "info"
	SeverityWarning  AlertSeverity = "warning"
	SeverityCritical AlertSeverity = "critical"
)

// AlertConfig holds alerting configuration
type AlertConfig struct {
	SlackWebhook      string
	DiscordWebhook    string
	GenericWebhookURL string
	Enabled           bool
	MinSeverity       AlertSeverity // Only send alerts at or above this severity
}

// Alerter sends notifications when actions are taken
type Alerter struct {
	mu       sync.RWMutex
	config   AlertConfig
	client   *http.Client
	lastSent map[string]time.Time
	cooldown time.Duration
}

// NewAlerter creates a new alerter
func NewAlerter(config AlertConfig) *Alerter {
	return &Alerter{
		config:   config,
		client:   &http.Client{Timeout: 5 * time.Second},
		lastSent: make(map[string]time.Time),
		cooldown: 5 * time.Minute,
	}
}

// SetCooldown changes the cooldown period
func (a *Alerter) SetCooldown(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cooldown = d
}

// SlackMessage represents a Slack webhook payload
type SlackMessage struct {
	Text        string       `json:"text"`
	Username    string       `json:"username,omitempty"`
	IconEmoji   string       `json:"icon_emoji,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Attachment represents a Slack attachment
type Attachment struct {
	Color  string  `json:"color"`
	Title  string  `json:"title"`
	Text   string  `json:"text"`
	Footer string  `json:"footer"`
	Fields []Field `json:"fields,omitempty"`
}

// Field for Slack attachment fields
type Field struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Short bool   `json:"short"`
}

// DiscordMessage represents a Discord webhook payload
type DiscordMessage struct {
	Content string         `json:"content"`
	Embeds  []DiscordEmbed `json:"embeds,omitempty"`
}

// DiscordEmbed represents a Discord embed
type DiscordEmbed struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Color       int            `json:"color"`
	Footer      Footer         `json:"footer,omitempty"`
	Fields      []DiscordField `json:"fields,omitempty"`
	Timestamp   string         `json:"timestamp,omitempty"`
}

// DiscordField for embed fields
type DiscordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

// Footer for Discord embeds
type Footer struct {
	Text string `json:"text"`
}

// GenericWebhookPayload for custom integrations
type GenericWebhookPayload struct {
	Type      string                 `json:"type"`
	Severity  AlertSeverity          `json:"severity"`
	Timestamp time.Time              `json:"timestamp"`
	Title     string                 `json:"title"`
	Message   string                 `json:"message"`
	Details   map[string]interface{} `json:"details"`
	Source    string                 `json:"source"`
}

// canSend checks if an alert can be sent based on cooldown
func (a *Alerter) canSend(key string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if lastTime, exists := a.lastSent[key]; exists {
		return time.Since(lastTime) >= a.cooldown
	}
	return true
}

// recordSent records that an alert was sent
func (a *Alerter) recordSent(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lastSent[key] = time.Now()
}

// severityPriority returns numeric priority for severity comparison
func severityPriority(s AlertSeverity) int {
	switch s {
	case SeverityInfo:
		return 1
	case SeverityWarning:
		return 2
	case SeverityCritical:
		return 3
	default:
		return 0
	}
}

// shouldSend checks if alert meets minimum severity
func (a *Alerter) shouldSend(severity AlertSeverity) bool {
	if !a.config.Enabled {
		return false
	}
	return severityPriority(severity) >= severityPriority(a.config.MinSeverity)
}

// SendActionAlert sends an alert about an action taken
func (a *Alerter) SendActionAlert(action, target, reason string, success bool) {
	severity := SeverityInfo
	if !success {
		severity = SeverityWarning
	}

	if !a.shouldSend(severity) {
		return
	}

	key := fmt.Sprintf("action-%s-%s", action, target)
	if !a.canSend(key) {
		return
	}
	a.recordSent(key)

	status := "✅ SUCCESS"
	color := "#36a64f"
	discordColor := 3066993
	if !success {
		status = "❌ FAILED"
		color = "#dc3545"
		discordColor = 15158332
	}

	if a.config.SlackWebhook != "" {
		go a.sendSlack(action, target, reason, status, color)
	}

	if a.config.DiscordWebhook != "" {
		go a.sendDiscord(action, target, reason, status, discordColor)
	}

	if a.config.GenericWebhookURL != "" {
		go a.sendGenericWebhook("action", severity, action, reason, map[string]interface{}{
			"target":  target,
			"success": success,
		})
	}
}

// SendAnomalyAlert sends an alert about detected anomalies
func (a *Alerter) SendAnomalyAlert(anomalyType, metric string, value, expected, deviation float64, severity AlertSeverity) {
	if !a.shouldSend(severity) {
		return
	}

	key := fmt.Sprintf("anomaly-%s-%s", anomalyType, metric)
	if !a.canSend(key) {
		return
	}
	a.recordSent(key)

	title := fmt.Sprintf("🚨 Anomaly Detected: %s", metric)
	message := fmt.Sprintf("Type: %s\nValue: %.2f (expected: %.2f)\nDeviation: %.2f σ", anomalyType, value, expected, deviation)

	color := "#ffc107"
	discordColor := 16763904
	if severity == SeverityCritical {
		color = "#dc3545"
		discordColor = 15158332
	}

	if a.config.SlackWebhook != "" {
		go a.sendSlackRich(title, message, color, map[string]string{
			"Metric":    metric,
			"Value":     fmt.Sprintf("%.2f", value),
			"Expected":  fmt.Sprintf("%.2f", expected),
			"Deviation": fmt.Sprintf("%.2f σ", deviation),
			"Severity":  string(severity),
		})
	}

	if a.config.DiscordWebhook != "" {
		go a.sendDiscordRich(title, message, discordColor, map[string]string{
			"Metric":   metric,
			"Value":    fmt.Sprintf("%.2f", value),
			"Severity": string(severity),
		})
	}

	if a.config.GenericWebhookURL != "" {
		go a.sendGenericWebhook("anomaly", severity, title, message, map[string]interface{}{
			"anomaly_type": anomalyType,
			"metric":       metric,
			"value":        value,
			"expected":     expected,
			"deviation":    deviation,
		})
	}
}

// SendRecoveryAlert sends an alert when system recovers
func (a *Alerter) SendRecoveryAlert(previousState, newState string) {
	if !a.shouldSend(SeverityInfo) {
		return
	}

	key := "recovery"
	if !a.canSend(key) {
		return
	}
	a.recordSent(key)

	if a.config.SlackWebhook != "" {
		msg := SlackMessage{
			Username:  "K8s Self-Healer",
			IconEmoji: ":white_check_mark:",
			Attachments: []Attachment{
				{
					Color: "#36a64f",
					Title: "🎉 System Recovered!",
					Text:  fmt.Sprintf("`%s` → `%s`", previousState, newState),
				},
			},
		}
		data, _ := json.Marshal(msg)
		a.client.Post(a.config.SlackWebhook, "application/json", bytes.NewBuffer(data))
	}

	if a.config.DiscordWebhook != "" {
		msg := DiscordMessage{
			Embeds: []DiscordEmbed{
				{
					Title:       "🎉 System Recovered!",
					Description: fmt.Sprintf("`%s` → `%s`", previousState, newState),
					Color:       3066993,
				},
			},
		}
		data, _ := json.Marshal(msg)
		a.client.Post(a.config.DiscordWebhook, "application/json", bytes.NewBuffer(data))
	}

	if a.config.GenericWebhookURL != "" {
		go a.sendGenericWebhook("recovery", SeverityInfo, "System Recovered",
			fmt.Sprintf("%s → %s", previousState, newState), nil)
	}
}

// SendCriticalAlert sends an urgent alert
func (a *Alerter) SendCriticalAlert(title, message string, details map[string]interface{}) {
	if !a.shouldSend(SeverityCritical) {
		return
	}

	if a.config.SlackWebhook != "" {
		msg := SlackMessage{
			Text:      fmt.Sprintf("🚨 *CRITICAL: %s*", title),
			Username:  "K8s Self-Healer",
			IconEmoji: ":rotating_light:",
			Attachments: []Attachment{
				{
					Color: "#dc3545",
					Title: title,
					Text:  message,
				},
			},
		}
		data, _ := json.Marshal(msg)
		a.client.Post(a.config.SlackWebhook, "application/json", bytes.NewBuffer(data))
	}

	if a.config.DiscordWebhook != "" {
		msg := DiscordMessage{
			Content: "@everyone 🚨 **CRITICAL ALERT**",
			Embeds: []DiscordEmbed{
				{
					Title:       title,
					Description: message,
					Color:       15158332,
					Timestamp:   time.Now().Format(time.RFC3339),
				},
			},
		}
		data, _ := json.Marshal(msg)
		a.client.Post(a.config.DiscordWebhook, "application/json", bytes.NewBuffer(data))
	}

	if a.config.GenericWebhookURL != "" {
		go a.sendGenericWebhook("critical", SeverityCritical, title, message, details)
	}
}

// SendTrainingUpdate sends an update about training progress
func (a *Alerter) SendTrainingUpdate(episode, totalEpisodes int, avgReward, explorationRate float64) {
	if !a.shouldSend(SeverityInfo) {
		return
	}

	// Only send every 10 episodes
	if episode%10 != 0 {
		return
	}

	key := fmt.Sprintf("training-%d", episode)
	if !a.canSend(key) {
		return
	}
	a.recordSent(key)

	title := fmt.Sprintf("📊 Training Progress: Episode %d/%d", episode, totalEpisodes)
	message := fmt.Sprintf("Avg Reward: %.2f | ε: %.4f", avgReward, explorationRate)

	if a.config.SlackWebhook != "" {
		msg := SlackMessage{
			Text: fmt.Sprintf("%s\n%s", title, message),
		}
		data, _ := json.Marshal(msg)
		a.client.Post(a.config.SlackWebhook, "application/json", bytes.NewBuffer(data))
	}
}

func (a *Alerter) sendSlack(action, target, reason, status, color string) {
	msg := SlackMessage{
		Username:  "K8s Self-Healer",
		IconEmoji: ":robot_face:",
		Attachments: []Attachment{
			{
				Color:  color,
				Title:  fmt.Sprintf("%s - %s", status, action),
				Text:   fmt.Sprintf("*Target:* %s\n*Reason:* %s", target, reason),
				Footer: fmt.Sprintf("Self-Healing K8s Agent | %s", time.Now().Format(time.RFC1123)),
			},
		},
	}

	data, _ := json.Marshal(msg)
	resp, err := a.client.Post(a.config.SlackWebhook, "application/json", bytes.NewBuffer(data))
	if err != nil {
		log.Printf("⚠️  Failed to send Slack alert: %v", err)
		return
	}
	defer resp.Body.Close()
}

func (a *Alerter) sendSlackRich(title, message, color string, fields map[string]string) {
	var slackFields []Field
	for k, v := range fields {
		slackFields = append(slackFields, Field{Title: k, Value: v, Short: true})
	}

	msg := SlackMessage{
		Username:  "K8s Self-Healer",
		IconEmoji: ":robot_face:",
		Attachments: []Attachment{
			{
				Color:  color,
				Title:  title,
				Text:   message,
				Fields: slackFields,
				Footer: fmt.Sprintf("Self-Healing K8s Agent | %s", time.Now().Format(time.RFC1123)),
			},
		},
	}

	data, _ := json.Marshal(msg)
	resp, err := a.client.Post(a.config.SlackWebhook, "application/json", bytes.NewBuffer(data))
	if err != nil {
		log.Printf("⚠️  Failed to send Slack alert: %v", err)
		return
	}
	defer resp.Body.Close()
}

func (a *Alerter) sendDiscord(action, target, reason, status string, color int) {
	msg := DiscordMessage{
		Embeds: []DiscordEmbed{
			{
				Title:       fmt.Sprintf("%s - %s", status, action),
				Description: fmt.Sprintf("**Target:** %s\n**Reason:** %s", target, reason),
				Color:       color,
				Footer:      Footer{Text: "Self-Healing K8s Agent"},
				Timestamp:   time.Now().Format(time.RFC3339),
			},
		},
	}

	data, _ := json.Marshal(msg)
	resp, err := a.client.Post(a.config.DiscordWebhook, "application/json", bytes.NewBuffer(data))
	if err != nil {
		log.Printf("⚠️  Failed to send Discord alert: %v", err)
		return
	}
	defer resp.Body.Close()
}

func (a *Alerter) sendDiscordRich(title, message string, color int, fields map[string]string) {
	var discordFields []DiscordField
	for k, v := range fields {
		discordFields = append(discordFields, DiscordField{Name: k, Value: v, Inline: true})
	}

	msg := DiscordMessage{
		Embeds: []DiscordEmbed{
			{
				Title:       title,
				Description: message,
				Color:       color,
				Fields:      discordFields,
				Footer:      Footer{Text: "Self-Healing K8s Agent"},
				Timestamp:   time.Now().Format(time.RFC3339),
			},
		},
	}

	data, _ := json.Marshal(msg)
	resp, err := a.client.Post(a.config.DiscordWebhook, "application/json", bytes.NewBuffer(data))
	if err != nil {
		log.Printf("⚠️  Failed to send Discord alert: %v", err)
		return
	}
	defer resp.Body.Close()
}

func (a *Alerter) sendGenericWebhook(alertType string, severity AlertSeverity, title, message string, details map[string]interface{}) {
	payload := GenericWebhookPayload{
		Type:      alertType,
		Severity:  severity,
		Timestamp: time.Now(),
		Title:     title,
		Message:   message,
		Details:   details,
		Source:    "self-healing-k8s",
	}

	data, _ := json.Marshal(payload)
	resp, err := a.client.Post(a.config.GenericWebhookURL, "application/json", bytes.NewBuffer(data))
	if err != nil {
		log.Printf("⚠️  Failed to send generic webhook: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		log.Printf("⚠️  Webhook returned status %d", resp.StatusCode)
	}
}
