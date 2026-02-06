package dashboard

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// Stats holds real-time statistics for the web dashboard
type Stats struct {
	mu sync.RWMutex

	// Agent Info
	Mode            string  `json:"mode"`
	AgentType       string  `json:"agent_type"`
	Episode         int     `json:"episode"`
	TotalEpisodes   int     `json:"total_episodes"`
	Step            int     `json:"step"`
	ExplorationRate float64 `json:"exploration_rate"`
	QTableSize      int     `json:"q_table_size"`

	// State Info
	CurrentState string `json:"current_state"`
	HealthStatus string `json:"health_status"`

	// Action Info
	LastAction   string         `json:"last_action"`
	ActionCounts map[string]int `json:"action_counts"`

	// Reward Info
	LastReward    float64   `json:"last_reward"`
	TotalReward   float64   `json:"total_reward"`
	RecentRewards []float64 `json:"recent_rewards"`

	// Pod Info
	PodCount      int       `json:"pod_count"`
	HealthyPods   int       `json:"healthy_pods"`
	UnhealthyPods int       `json:"unhealthy_pods"`
	PodStatuses   []PodInfo `json:"pod_statuses"`

	// History
	ActionHistory []ActionEvent `json:"action_history"`
	RewardHistory []RewardPoint `json:"reward_history"`
	StateHistory  []StatePoint  `json:"state_history"`

	// Timestamps
	StartTime  time.Time `json:"start_time"`
	LastUpdate time.Time `json:"last_update"`
}

// PodInfo represents a pod's status
type PodInfo struct {
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	Restarts    int     `json:"restarts"`
	CPUUsage    float64 `json:"cpu_usage"`
	MemoryUsage float64 `json:"memory_usage"`
}

// ActionEvent represents a single action taken
type ActionEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Success   bool      `json:"success"`
	Reward    float64   `json:"reward"`
}

// RewardPoint for time-series plotting
type RewardPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
	Episode   int       `json:"episode"`
}

// StatePoint for state tracking
type StatePoint struct {
	Timestamp    time.Time `json:"timestamp"`
	CPU          int       `json:"cpu"`
	Memory       int       `json:"memory"`
	Restarts     int       `json:"restarts"`
	HealthStatus int       `json:"health_status"`
}

// NewStats creates a new stats instance
func NewStats() *Stats {
	return &Stats{
		ActionCounts:  make(map[string]int),
		RecentRewards: make([]float64, 0, 100),
		PodStatuses:   make([]PodInfo, 0),
		ActionHistory: make([]ActionEvent, 0, 100),
		RewardHistory: make([]RewardPoint, 0, 500),
		StateHistory:  make([]StatePoint, 0, 500),
		StartTime:     time.Now(),
	}
}

// Update methods for thread-safe updates
func (s *Stats) SetMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Mode = mode
}

func (s *Stats) SetAgentType(agentType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AgentType = agentType
}

func (s *Stats) SetEpisode(episode, total int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Episode = episode
	s.TotalEpisodes = total
}

func (s *Stats) SetStep(step int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Step = step
	s.LastUpdate = time.Now()
}

func (s *Stats) SetState(state string, health string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CurrentState = state
	s.HealthStatus = health
}

func (s *Stats) SetExplorationRate(rate float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ExplorationRate = rate
}

func (s *Stats) SetQTableSize(size int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.QTableSize = size
}

func (s *Stats) RecordAction(action string, target string, success bool, reward float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.LastAction = action
	s.ActionCounts[action]++

	event := ActionEvent{
		Timestamp: time.Now(),
		Action:    action,
		Target:    target,
		Success:   success,
		Reward:    reward,
	}

	s.ActionHistory = append(s.ActionHistory, event)
	if len(s.ActionHistory) > 100 {
		s.ActionHistory = s.ActionHistory[1:]
	}
}

func (s *Stats) RecordReward(reward float64, episode int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.LastReward = reward
	s.TotalReward += reward

	s.RecentRewards = append(s.RecentRewards, reward)
	if len(s.RecentRewards) > 100 {
		s.RecentRewards = s.RecentRewards[1:]
	}

	point := RewardPoint{
		Timestamp: time.Now(),
		Value:     reward,
		Episode:   episode,
	}
	s.RewardHistory = append(s.RewardHistory, point)
	if len(s.RewardHistory) > 500 {
		s.RewardHistory = s.RewardHistory[1:]
	}
}

func (s *Stats) RecordState(cpu, memory, restarts, health int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	point := StatePoint{
		Timestamp:    time.Now(),
		CPU:          cpu,
		Memory:       memory,
		Restarts:     restarts,
		HealthStatus: health,
	}
	s.StateHistory = append(s.StateHistory, point)
	if len(s.StateHistory) > 500 {
		s.StateHistory = s.StateHistory[1:]
	}
}

func (s *Stats) SetPodInfo(pods []PodInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.PodStatuses = pods
	s.PodCount = len(pods)
	s.HealthyPods = 0
	s.UnhealthyPods = 0

	for _, p := range pods {
		if p.Status == "Running" && p.Restarts < 3 {
			s.HealthyPods++
		} else {
			s.UnhealthyPods++
		}
	}
}

func (s *Stats) ToJSON() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.Marshal(s)
}

// Server runs the dashboard HTTP server
type Server struct {
	stats *Stats
	port  int
}

// NewServer creates a new dashboard server
func NewServer(stats *Stats, port int) *Server {
	return &Server{
		stats: stats,
		port:  port,
	}
}

// Start starts the dashboard server
func (s *Server) Start() {
	http.HandleFunc("/", s.handleDashboard)
	http.HandleFunc("/api/stats", s.handleStats)
	http.HandleFunc("/api/actions", s.handleActions)
	http.HandleFunc("/api/rewards", s.handleRewards)
	http.HandleFunc("/api/states", s.handleStates)

	addr := fmt.Sprintf(":%d", s.port)
	log.Printf("📊 Dashboard server starting on http://localhost%s", addr)
	go http.ListenAndServe(addr, nil)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	data, _ := s.stats.ToJSON()
	w.Write(data)
}

func (s *Server) handleActions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	s.stats.mu.RLock()
	data, _ := json.Marshal(s.stats.ActionHistory)
	s.stats.mu.RUnlock()
	w.Write(data)
}

func (s *Server) handleRewards(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	s.stats.mu.RLock()
	data, _ := json.Marshal(s.stats.RewardHistory)
	s.stats.mu.RUnlock()
	w.Write(data)
}

func (s *Server) handleStates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	s.stats.mu.RLock()
	data, _ := json.Marshal(s.stats.StateHistory)
	s.stats.mu.RUnlock()
	w.Write(data)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(dashboardHTML))
}

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>🤖 Self-Healing K8s Dashboard</title>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <style>
        * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
        }
        
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
            background: linear-gradient(135deg, #0f0c29 0%, #302b63 50%, #24243e 100%);
            color: #fff;
            min-height: 100vh;
            padding: 20px;
        }
        
        .header {
            text-align: center;
            margin-bottom: 30px;
        }
        
        .header h1 {
            font-size: 2.5em;
            background: linear-gradient(90deg, #4ecca3, #38ef7d);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
            margin-bottom: 10px;
        }
        
        .header .mode-badge {
            display: inline-block;
            padding: 8px 20px;
            border-radius: 20px;
            font-weight: bold;
            text-transform: uppercase;
            letter-spacing: 2px;
        }
        
        .mode-train { background: linear-gradient(90deg, #f093fb, #f5576c); }
        .mode-inference { background: linear-gradient(90deg, #4facfe, #00f2fe); }
        
        .grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
            gap: 20px;
            margin-bottom: 30px;
        }
        
        .card {
            background: rgba(255, 255, 255, 0.05);
            backdrop-filter: blur(10px);
            border: 1px solid rgba(255, 255, 255, 0.1);
            border-radius: 16px;
            padding: 24px;
            transition: transform 0.3s, box-shadow 0.3s;
        }
        
        .card:hover {
            transform: translateY(-5px);
            box-shadow: 0 20px 40px rgba(0, 0, 0, 0.3);
        }
        
        .card-title {
            color: #888;
            font-size: 0.85em;
            text-transform: uppercase;
            letter-spacing: 1px;
            margin-bottom: 10px;
        }
        
        .card-value {
            font-size: 2.5em;
            font-weight: bold;
            background: linear-gradient(90deg, #4ecca3, #38ef7d);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
        }
        
        .card-value.warning {
            background: linear-gradient(90deg, #f093fb, #f5576c);
            -webkit-background-clip: text;
        }
        
        .chart-container {
            background: rgba(255, 255, 255, 0.05);
            backdrop-filter: blur(10px);
            border: 1px solid rgba(255, 255, 255, 0.1);
            border-radius: 16px;
            padding: 24px;
            margin-bottom: 30px;
        }
        
        .chart-title {
            color: #fff;
            font-size: 1.2em;
            margin-bottom: 15px;
        }
        
        .pods-grid {
            display: grid;
            grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
            gap: 15px;
        }
        
        .pod-card {
            background: rgba(0, 0, 0, 0.3);
            border-radius: 12px;
            padding: 15px;
            text-align: center;
        }
        
        .pod-card.healthy { border-left: 4px solid #4ecca3; }
        .pod-card.unhealthy { border-left: 4px solid #f5576c; }
        
        .pod-name {
            font-size: 0.85em;
            color: #aaa;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
        }
        
        .pod-status {
            font-size: 1.1em;
            font-weight: bold;
            margin-top: 5px;
        }
        
        .action-timeline {
            max-height: 300px;
            overflow-y: auto;
        }
        
        .action-item {
            display: flex;
            align-items: center;
            padding: 12px;
            border-bottom: 1px solid rgba(255, 255, 255, 0.1);
        }
        
        .action-icon {
            width: 36px;
            height: 36px;
            border-radius: 50%;
            display: flex;
            align-items: center;
            justify-content: center;
            margin-right: 12px;
            font-size: 1.2em;
        }
        
        .action-restart { background: #f5576c33; }
        .action-scale { background: #4facfe33; }
        .action-nothing { background: #4ecca333; }
        
        .action-details {
            flex: 1;
        }
        
        .action-name { font-weight: bold; }
        .action-time { font-size: 0.8em; color: #888; }
        .action-reward { font-weight: bold; }
        .action-reward.positive { color: #4ecca3; }
        .action-reward.negative { color: #f5576c; }
        
        .state-display {
            font-family: monospace;
            font-size: 0.95em;
            background: rgba(0, 0, 0, 0.3);
            padding: 12px;
            border-radius: 8px;
            margin-top: 10px;
        }
        
        @keyframes pulse {
            0%, 100% { opacity: 1; }
            50% { opacity: 0.5; }
        }
        
        .live-indicator {
            display: inline-block;
            width: 10px;
            height: 10px;
            background: #4ecca3;
            border-radius: 50%;
            animation: pulse 1s infinite;
            margin-right: 8px;
        }
    </style>
</head>
<body>
    <div class="header">
        <h1>🤖 Self-Healing Kubernetes</h1>
        <span class="mode-badge mode-train" id="mode-badge">TRAINING</span>
        <p style="margin-top: 15px; color: #888;">
            <span class="live-indicator"></span>
            Real-time monitoring • <span id="agent-type">Q-Learning</span> Agent
        </p>
    </div>
    
    <div class="grid">
        <div class="card">
            <div class="card-title">Episode / Step</div>
            <div class="card-value" id="episode">0/0</div>
            <div style="margin-top: 10px; color: #888;">Step: <span id="step">0</span></div>
        </div>
        <div class="card">
            <div class="card-title">Current State</div>
            <div class="state-display" id="state">Loading...</div>
        </div>
        <div class="card">
            <div class="card-title">Last Action</div>
            <div class="card-value" id="action" style="font-size: 1.4em;">-</div>
        </div>
        <div class="card">
            <div class="card-title">Last Reward</div>
            <div class="card-value" id="reward">0.00</div>
        </div>
        <div class="card">
            <div class="card-title">Total Reward</div>
            <div class="card-value" id="total-reward">0.00</div>
        </div>
        <div class="card">
            <div class="card-title">Exploration Rate (ε)</div>
            <div class="card-value" id="epsilon">1.0000</div>
        </div>
        <div class="card">
            <div class="card-title">Q-Table Size</div>
            <div class="card-value" id="qtable-size">0</div>
            <div style="margin-top: 10px; color: #888;">states explored</div>
        </div>
        <div class="card">
            <div class="card-title">Pod Health</div>
            <div class="card-value" id="pod-health">0/0</div>
            <div style="margin-top: 10px; color: #888;">healthy/total</div>
        </div>
    </div>
    
    <div class="chart-container">
        <div class="chart-title">📈 Reward Over Time</div>
        <canvas id="rewardChart" height="100"></canvas>
    </div>
    
    <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 20px;">
        <div class="chart-container">
            <div class="chart-title">📊 Action Distribution</div>
            <canvas id="actionChart" height="150"></canvas>
        </div>
        <div class="chart-container">
            <div class="chart-title">⏱️ Action Timeline</div>
            <div class="action-timeline" id="action-timeline">
                <p style="color: #888; text-align: center; padding: 20px;">No actions yet...</p>
            </div>
        </div>
    </div>
    
    <div class="chart-container">
        <div class="chart-title">🖥️ Pod Status</div>
        <div class="pods-grid" id="pods-grid">
            <p style="color: #888; text-align: center; padding: 20px;">Loading pod information...</p>
        </div>
    </div>

    <script>
        // Initialize charts
        const rewardCtx = document.getElementById('rewardChart').getContext('2d');
        const rewardChart = new Chart(rewardCtx, {
            type: 'line',
            data: {
                labels: [],
                datasets: [{
                    label: 'Reward',
                    data: [],
                    borderColor: '#4ecca3',
                    backgroundColor: 'rgba(78, 204, 163, 0.1)',
                    fill: true,
                    tension: 0.4
                }]
            },
            options: {
                responsive: true,
                plugins: { legend: { display: false } },
                scales: {
                    x: { display: false },
                    y: { grid: { color: 'rgba(255,255,255,0.1)' }, ticks: { color: '#888' } }
                }
            }
        });

        const actionCtx = document.getElementById('actionChart').getContext('2d');
        const actionChart = new Chart(actionCtx, {
            type: 'doughnut',
            data: {
                labels: ['DO_NOTHING', 'RESTART_POD', 'SCALE_UP', 'SCALE_DOWN'],
                datasets: [{
                    data: [0, 0, 0, 0],
                    backgroundColor: ['#4ecca3', '#f5576c', '#4facfe', '#f093fb']
                }]
            },
            options: {
                responsive: true,
                plugins: {
                    legend: { position: 'right', labels: { color: '#fff' } }
                }
            }
        });

        // Fetch and update data
        async function updateDashboard() {
            try {
                const resp = await fetch('/api/stats');
                const data = await resp.json();
                
                // Update mode badge
                const badge = document.getElementById('mode-badge');
                badge.textContent = data.mode.toUpperCase();
                badge.className = 'mode-badge mode-' + data.mode;
                
                document.getElementById('agent-type').textContent = data.agent_type || 'Q-Learning';
                document.getElementById('episode').textContent = data.episode + '/' + data.total_episodes;
                document.getElementById('step').textContent = data.step;
                document.getElementById('state').textContent = data.current_state || 'Unknown';
                document.getElementById('action').textContent = data.last_action || '-';
                
                const rewardEl = document.getElementById('reward');
                rewardEl.textContent = (data.last_reward || 0).toFixed(2);
                rewardEl.className = 'card-value' + (data.last_reward < 0 ? ' warning' : '');
                
                document.getElementById('total-reward').textContent = (data.total_reward || 0).toFixed(2);
                document.getElementById('epsilon').textContent = (data.exploration_rate || 0).toFixed(4);
                document.getElementById('qtable-size').textContent = data.q_table_size || 0;
                document.getElementById('pod-health').textContent = 
                    (data.healthy_pods || 0) + '/' + (data.pod_count || 0);

                // Update reward chart
                if (data.recent_rewards && data.recent_rewards.length > 0) {
                    rewardChart.data.labels = data.recent_rewards.map((_, i) => i);
                    rewardChart.data.datasets[0].data = data.recent_rewards;
                    rewardChart.update('none');
                }

                // Update action chart
                if (data.action_counts) {
                    actionChart.data.datasets[0].data = [
                        data.action_counts['DO_NOTHING'] || 0,
                        data.action_counts['RESTART_POD'] || 0,
                        data.action_counts['SCALE_UP'] || 0,
                        data.action_counts['SCALE_DOWN'] || 0
                    ];
                    actionChart.update('none');
                }

                // Update action timeline
                if (data.action_history && data.action_history.length > 0) {
                    const timeline = document.getElementById('action-timeline');
                    timeline.innerHTML = data.action_history.slice(-10).reverse().map(a => {
                        const icon = a.action.includes('RESTART') ? '🔄' : 
                                   a.action.includes('SCALE') ? '📊' : '💤';
                        const iconClass = a.action.includes('RESTART') ? 'action-restart' : 
                                        a.action.includes('SCALE') ? 'action-scale' : 'action-nothing';
                        const rewardClass = a.reward >= 0 ? 'positive' : 'negative';
                        const time = new Date(a.timestamp).toLocaleTimeString();
                        return '<div class="action-item">' +
                            '<div class="action-icon ' + iconClass + '">' + icon + '</div>' +
                            '<div class="action-details">' +
                                '<div class="action-name">' + a.action + '</div>' +
                                '<div class="action-time">' + time + '</div>' +
                            '</div>' +
                            '<div class="action-reward ' + rewardClass + '">' + 
                                (a.reward >= 0 ? '+' : '') + a.reward.toFixed(1) + 
                            '</div>' +
                        '</div>';
                    }).join('');
                }

                // Update pod grid
                if (data.pod_statuses && data.pod_statuses.length > 0) {
                    const grid = document.getElementById('pods-grid');
                    grid.innerHTML = data.pod_statuses.map(p => {
                        const healthClass = p.status === 'Running' && p.restarts < 3 ? 'healthy' : 'unhealthy';
                        return '<div class="pod-card ' + healthClass + '">' +
                            '<div class="pod-name" title="' + p.name + '">' + p.name.slice(-20) + '</div>' +
                            '<div class="pod-status">' + p.status + '</div>' +
                            '<div style="font-size: 0.8em; color: #888; margin-top: 5px;">R:' + p.restarts + '</div>' +
                        '</div>';
                    }).join('');
                }
            } catch (e) {
                console.error('Failed to update dashboard:', e);
            }
        }

        // Initial update and set interval
        updateDashboard();
        setInterval(updateDashboard, 1000);
    </script>
</body>
</html>
`
