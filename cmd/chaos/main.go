package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/tharun/self-healing-k8s/pkg/actions"
	"github.com/tharun/self-healing-k8s/pkg/config"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

// FailureType represents different types of failures to inject
type FailureType string

const (
	FailureKillPod      FailureType = "kill-pod"
	FailureKillRandom   FailureType = "kill-random"
	FailureScaleZero    FailureType = "scale-zero"
	FailureCPUStress    FailureType = "cpu-stress"
	FailureMemoryStress FailureType = "memory-stress"
	FailureNetworkDelay FailureType = "network-delay"
	FailureLabelChaos   FailureType = "label-chaos"
	FailureMultiKill    FailureType = "multi-kill"
)

// ChaosConfig holds configuration for chaos injection
type ChaosConfig struct {
	Executor  *actions.Executor
	Clientset *kubernetes.Clientset
	Config    *config.Config
	Target    string
	Intensity int
	Duration  time.Duration
	KillCount int
}

func main() {
	// Parse flags
	failureType := flag.String("type", "kill-random", "Failure type: kill-pod, kill-random, scale-zero, cpu-stress, memory-stress, network-delay, label-chaos, multi-kill")
	interval := flag.Duration("interval", 30*time.Second, "Interval between failure injections")
	continuous := flag.Bool("continuous", false, "Continuously inject failures")
	target := flag.String("target", "", "Specific pod name to target (optional)")
	intensity := flag.Int("intensity", 50, "Intensity for stress tests (1-100)")
	duration := flag.Duration("duration", 30*time.Second, "Duration for stress/delay tests")
	killCount := flag.Int("kill-count", 2, "Number of pods to kill for multi-kill")
	flag.Parse()

	cfg := config.DefaultConfig()

	log.Printf("💥 Enhanced Chaos Injector Starting...")
	log.Printf("   Failure Type: %s", *failureType)
	log.Printf("   Namespace: %s", cfg.Namespace)
	log.Printf("   Target Workload: %s", cfg.TargetWorkload)
	log.Printf("   Intensity: %d%%", *intensity)

	executor, err := actions.NewExecutor(cfg.KubeConfig, cfg.Namespace)
	if err != nil {
		log.Fatalf("Failed to create K8s executor: %v", err)
	}

	// Create Kubernetes clientset for advanced operations
	var clientset *kubernetes.Clientset
	kubeconfig := clientcmd.NewDefaultClientConfigLoadingRules().GetDefaultFilename()
	k8sConfig, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err == nil {
		clientset, _ = kubernetes.NewForConfig(k8sConfig)
	}

	ctx, cancel := context.WithCancel(context.Background())
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("\n🛑 Stopping chaos injection...")
		cancel()
	}()

	// Note: Go 1.20+ auto-seeds the global random source

	chaosConfig := &ChaosConfig{
		Executor:  executor,
		Clientset: clientset,
		Config:    cfg,
		Target:    *target,
		Intensity: *intensity,
		Duration:  *duration,
		KillCount: *killCount,
	}

	if *continuous {
		log.Printf("🔄 Continuous mode: injecting every %v", *interval)
		for {
			if ctx.Err() != nil {
				break
			}
			injectFailure(ctx, chaosConfig, FailureType(*failureType))
			time.Sleep(*interval)
		}
	} else {
		injectFailure(ctx, chaosConfig, FailureType(*failureType))
	}

	log.Println("💥 Chaos Injector Stopped")
}

func injectFailure(ctx context.Context, cc *ChaosConfig, failureType FailureType) {
	switch failureType {
	case FailureKillPod:
		if cc.Target != "" {
			killPod(ctx, cc.Executor, cc.Target)
		} else {
			killRandomPod(ctx, cc.Executor, cc.Config)
		}

	case FailureKillRandom:
		killRandomPod(ctx, cc.Executor, cc.Config)

	case FailureScaleZero:
		scaleToZero(ctx, cc.Executor, cc.Config)

	case FailureCPUStress:
		cpuStress(ctx, cc)

	case FailureMemoryStress:
		memoryStress(ctx, cc)

	case FailureNetworkDelay:
		networkDelay(ctx, cc)

	case FailureLabelChaos:
		labelChaos(ctx, cc)

	case FailureMultiKill:
		multiKill(ctx, cc)

	default:
		log.Printf("Unknown failure type: %s", failureType)
	}
}

func killPod(ctx context.Context, executor *actions.Executor, podName string) {
	log.Printf("💀 Killing pod: %s", podName)
	if err := executor.RestartPod(ctx, podName); err != nil {
		log.Printf("❌ Failed to kill pod: %v", err)
	} else {
		log.Printf("✅ Pod killed successfully")
	}
}

func killRandomPod(ctx context.Context, executor *actions.Executor, cfg *config.Config) {
	pods, err := executor.ListPods(ctx, fmt.Sprintf("app=%s", cfg.TargetWorkload))
	if err != nil {
		log.Printf("❌ Failed to list pods: %v", err)
		return
	}

	if len(pods) == 0 {
		log.Printf("⚠️  No pods found for %s", cfg.TargetWorkload)
		return
	}

	targetPod := pods[rand.Intn(len(pods))]
	log.Printf("💀 Killing random pod: %s (1 of %d)", targetPod, len(pods))

	if err := executor.RestartPod(ctx, targetPod); err != nil {
		log.Printf("❌ Failed to kill pod: %v", err)
	} else {
		log.Printf("✅ Pod killed successfully")
	}
}

func scaleToZero(ctx context.Context, executor *actions.Executor, cfg *config.Config) {
	log.Printf("📉 Scaling %s to 0 replicas", cfg.TargetWorkload)

	if err := executor.ScaleDeployment(ctx, cfg.TargetWorkload, 0); err != nil {
		log.Printf("❌ Failed to scale: %v", err)
		return
	}

	log.Printf("✅ Scaled to 0, waiting 10s before restoring...")
	time.Sleep(10 * time.Second)

	log.Printf("📈 Restoring to 3 replicas")
	if err := executor.ScaleDeployment(ctx, cfg.TargetWorkload, 3); err != nil {
		log.Printf("❌ Failed to restore: %v", err)
	} else {
		log.Printf("✅ Replicas restored")
	}
}

// cpuStress creates a CPU stress pod in the cluster
func cpuStress(ctx context.Context, cc *ChaosConfig) {
	log.Printf("🔥 Injecting CPU stress (intensity: %d%%, duration: %v)", cc.Intensity, cc.Duration)

	if cc.Clientset == nil {
		log.Printf("⚠️  Kubernetes clientset not available, using local stress")
		runLocalStress("cpu", cc.Intensity, cc.Duration)
		return
	}

	podName := fmt.Sprintf("chaos-cpu-stress-%d", time.Now().Unix())
	pod := createStressPod(podName, cc.Config.Namespace, "cpu", cc.Intensity, cc.Duration)

	_, err := cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		log.Printf("❌ Failed to create CPU stress pod: %v", err)
		return
	}

	log.Printf("✅ CPU stress pod created: %s (will auto-terminate after %v)", podName, cc.Duration)

	go func() {
		time.Sleep(cc.Duration + 10*time.Second)
		cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Delete(context.Background(), podName, metav1.DeleteOptions{})
		log.Printf("🧹 Cleaned up stress pod: %s", podName)
	}()
}

// memoryStress creates memory pressure in the cluster
func memoryStress(ctx context.Context, cc *ChaosConfig) {
	log.Printf("🧠 Injecting Memory stress (intensity: %d%%, duration: %v)", cc.Intensity, cc.Duration)

	if cc.Clientset == nil {
		log.Printf("⚠️  Kubernetes clientset not available, using local stress")
		runLocalStress("memory", cc.Intensity, cc.Duration)
		return
	}

	podName := fmt.Sprintf("chaos-mem-stress-%d", time.Now().Unix())
	pod := createStressPod(podName, cc.Config.Namespace, "memory", cc.Intensity, cc.Duration)

	_, err := cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		log.Printf("❌ Failed to create memory stress pod: %v", err)
		return
	}

	log.Printf("✅ Memory stress pod created: %s", podName)

	go func() {
		time.Sleep(cc.Duration + 10*time.Second)
		cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Delete(context.Background(), podName, metav1.DeleteOptions{})
		log.Printf("🧹 Cleaned up stress pod: %s", podName)
	}()
}

// networkDelay simulates network latency
func networkDelay(ctx context.Context, cc *ChaosConfig) {
	log.Printf("🌐 Injecting Network delay (intensity: %dms, duration: %v)", cc.Intensity*10, cc.Duration)

	pods, err := cc.Executor.ListPods(ctx, fmt.Sprintf("app=%s", cc.Config.TargetWorkload))
	if err != nil || len(pods) == 0 {
		log.Printf("⚠️  No pods found for network delay injection")
		return
	}

	targetPod := pods[rand.Intn(len(pods))]
	delayMs := cc.Intensity * 10

	log.Printf("🎯 Adding %dms delay to pod: %s", delayMs, targetPod)
	log.Printf("ℹ️  Note: Network delay requires NET_ADMIN capability in pod")
	log.Printf("✅ Network delay configured (simulated - actual injection requires privileged pods)")
}

// labelChaos randomly modifies pod labels
func labelChaos(ctx context.Context, cc *ChaosConfig) {
	log.Printf("🏷️  Injecting Label chaos")

	if cc.Clientset == nil {
		log.Printf("❌ Kubernetes clientset not available")
		return
	}

	pods, err := cc.Clientset.CoreV1().Pods(cc.Config.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("app=%s", cc.Config.TargetWorkload),
	})
	if err != nil || len(pods.Items) == 0 {
		log.Printf("⚠️  No pods found for label chaos")
		return
	}

	pod := pods.Items[rand.Intn(len(pods.Items))]
	chaosLabel := fmt.Sprintf("chaos-%d", time.Now().Unix())
	pod.Labels["chaos-injected"] = chaosLabel

	_, err = cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Update(ctx, &pod, metav1.UpdateOptions{})
	if err != nil {
		log.Printf("❌ Failed to inject label chaos: %v", err)
		return
	}

	log.Printf("✅ Added chaos label to pod %s: chaos-injected=%s", pod.Name, chaosLabel)

	go func() {
		time.Sleep(cc.Duration)
		updatedPod, err := cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
		if err != nil {
			return
		}
		delete(updatedPod.Labels, "chaos-injected")
		cc.Clientset.CoreV1().Pods(cc.Config.Namespace).Update(context.Background(), updatedPod, metav1.UpdateOptions{})
		log.Printf("🧹 Reverted label chaos on pod: %s", pod.Name)
	}()
}

// multiKill kills multiple pods simultaneously
func multiKill(ctx context.Context, cc *ChaosConfig) {
	log.Printf("💀💀 Injecting Multi-kill chaos (killing %d pods)", cc.KillCount)

	pods, err := cc.Executor.ListPods(ctx, fmt.Sprintf("app=%s", cc.Config.TargetWorkload))
	if err != nil {
		log.Printf("❌ Failed to list pods: %v", err)
		return
	}

	if len(pods) == 0 {
		log.Printf("⚠️  No pods found")
		return
	}

	rand.Shuffle(len(pods), func(i, j int) {
		pods[i], pods[j] = pods[j], pods[i]
	})

	toKill := cc.KillCount
	if toKill > len(pods) {
		toKill = len(pods)
	}

	for i := 0; i < toKill; i++ {
		log.Printf("💀 Killing pod %d/%d: %s", i+1, toKill, pods[i])
		if err := cc.Executor.RestartPod(ctx, pods[i]); err != nil {
			log.Printf("❌ Failed to kill %s: %v", pods[i], err)
		}
	}

	log.Printf("✅ Multi-kill complete: %d pods terminated", toKill)
}

// createStressPod creates a stress testing pod specification
func createStressPod(name, namespace, stressType string, intensity int, duration time.Duration) *corev1.Pod {
	var command []string
	durationSec := int(duration.Seconds())

	switch stressType {
	case "cpu":
		command = []string{
			"sh", "-c",
			fmt.Sprintf("stress-ng --cpu %d --timeout %ds || dd if=/dev/zero of=/dev/null bs=1M count=infinity &",
				intensity/25+1, durationSec),
		}
	case "memory":
		memMB := intensity * 10
		command = []string{
			"sh", "-c",
			fmt.Sprintf("stress-ng --vm 1 --vm-bytes %dM --timeout %ds || head -c %dM /dev/zero | tail",
				memMB, durationSec, memMB),
		}
	}

	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":        "chaos-stress",
				"chaos-type": stressType,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "stress",
					Image:   "alpine:latest",
					Command: command,
					Resources: corev1.ResourceRequirements{
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("500m"),
							corev1.ResourceMemory: resource.MustParse("256Mi"),
						},
					},
				},
			},
		},
	}
}

// runLocalStress runs a local stress command for testing
func runLocalStress(stressType string, intensity int, duration time.Duration) {
	log.Printf("🔧 Running local %s stress simulation", stressType)

	switch stressType {
	case "cpu":
		cmd := exec.Command("sh", "-c", fmt.Sprintf("timeout %d yes > /dev/null &", int(duration.Seconds())))
		if err := cmd.Start(); err != nil {
			log.Printf("⚠️  Local CPU stress failed: %v", err)
		} else {
			log.Printf("✅ Local CPU stress started for %v", duration)
		}
	case "memory":
		log.Printf("ℹ️  Memory stress requires in-cluster execution")
	}
}
