package aws

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecsTypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// This file will be implemented to call AWS related functions (e.g. list ecs tasks, clusters, etc.)
type AWSClient struct {
	EcsClient          *ecs.Client
	SelectedClusterARN string
}

func NewAWSClient() *AWSClient {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		panic("unable to load SDK config, " + err.Error())
	}

	client := ecs.NewFromConfig(cfg)
	return &AWSClient{
		EcsClient:          client,
		SelectedClusterARN: "",
	}
}

func (c *AWSClient) ListClusters(ctx context.Context) ([]string, error) {
	output, err := c.EcsClient.ListClusters(ctx, &ecs.ListClustersInput{})
	if err != nil {
		return nil, err
	}

	return output.ClusterArns, nil
}

func (c *AWSClient) SetSelectedCluster(clusterARN string) {
	c.SelectedClusterARN = clusterARN
}

func (c *AWSClient) GetClusterServices(ctx context.Context) ([]string, error) {
	output, err := c.EcsClient.ListServices(ctx, &ecs.ListServicesInput{
		Cluster: &c.SelectedClusterARN,
	})
	if err != nil {
		return nil, err
	}

	return output.ServiceArns, nil
}

func (c *AWSClient) GetServiceTaskCount(ctx context.Context, serviceARN string) (int, error) {
	output, err := c.EcsClient.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:     &c.SelectedClusterARN,
		ServiceName: &serviceARN,
	})
	if err != nil {
		return 0, err
	}

	return len(output.TaskArns), nil
}

func (c *AWSClient) GetServiceDisplay(ctx context.Context) ([]string, error) {
	serviceArns, err := c.GetClusterServices(ctx)
	if err != nil {
		return nil, err
	}

	var displayServices []string
	for _, serviceArn := range serviceArns {
		taskCount, err := c.GetServiceTaskCount(ctx, serviceArn)
		if err != nil {
			// If we can't get count, just use the ARN
			displayServices = append(displayServices, serviceArn)
			continue
		}
		displayText := fmt.Sprintf("%s (%d tasks)", serviceArn, taskCount)
		displayServices = append(displayServices, displayText)
	}

	return displayServices, nil
}

func (c *AWSClient) GetServiceTasks(ctx context.Context, serviceARN string) ([]string, error) {
	output, err := c.EcsClient.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:     &c.SelectedClusterARN,
		ServiceName: &serviceARN,
	})
	if err != nil {
		return nil, err
	}

	return output.TaskArns, nil
}

func (c *AWSClient) GetTasksDisplay(ctx context.Context, serviceARN string) ([]string, error) {
	taskArns, err := c.GetServiceTasks(ctx, serviceARN)
	if err != nil {
		return nil, err
	}

	if len(taskArns) == 0 {
		return []string{}, nil
	}

	// Describe all tasks to get container counts and health
	describeOutput, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   taskArns,
	})
	if err != nil {
		// If describe fails, just return task ARNs
		return taskArns, nil
	}

	var displayTasks []string
	for _, task := range describeOutput.Tasks {
		containerCount := len(task.Containers)
		taskId := extractTaskId(*task.TaskArn)
		health := ""
		if task.HealthStatus != "" {
			health = fmt.Sprintf(" [%s]", task.HealthStatus)
		}
		displayText := fmt.Sprintf("%s (%d containers)%s", taskId, containerCount, health)
		displayTasks = append(displayTasks, displayText)
	}

	return displayTasks, nil
}

func extractTaskId(taskArn string) string {
	parts := strings.Split(taskArn, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return taskArn
}

func (c *AWSClient) GetTaskContainers(ctx context.Context, taskARN string) ([]string, error) {
	output, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   []string{taskARN},
	})
	if err != nil {
		return nil, err
	}

	var containerNames []string
	for _, task := range output.Tasks {
		for _, container := range task.Containers {
			containerNames = append(containerNames, *container.Name)
		}
	}

	return containerNames, nil
}

func (c *AWSClient) GetContainersDisplay(ctx context.Context, taskARN string) ([]string, error) {
	output, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   []string{taskARN},
	})
	if err != nil {
		return nil, err
	}

	var displayContainers []string
	for _, task := range output.Tasks {
		for _, container := range task.Containers {
			health := ""
			if container.HealthStatus != "" {
				health = fmt.Sprintf(" [%s]", container.HealthStatus)
			}
			displayText := fmt.Sprintf("%s%s", *container.Name, health)
			displayContainers = append(displayContainers, displayText)
		}
	}

	return displayContainers, nil
}

func (c *AWSClient) ExecIntoContainer(ctx context.Context, taskARN string, containerName string) error {
	//aws ecs execute-command --cluster compute-uat-- --task arn:aws:ecs:us-east-1::task/compute-uat--MlEuxpKbWmsB --container App --interactive --command "/bin/sh"
	buildCommand := []string{
		"aws",
		"ecs",
		"execute-command",
		"--cluster",
		c.SelectedClusterARN,
		"--task",
		taskARN,
		"--container",
		containerName,
		"--interactive",
		"--command",
		"/bin/sh",
	}

	cmd := exec.CommandContext(ctx, buildCommand[0], buildCommand[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return err
	}

	return nil
}

func (c *AWSClient) GetLogConfiguration(
	ctx context.Context,
	taskARN string,
	containerName string,
) (logGroup string, streamPrefix string, err error) {
	// Describe the task to get its task definition ARN
	taskOutput, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   []string{taskARN},
	})
	if err != nil {
		return "", "", fmt.Errorf("describe tasks: %w", err)
	}

	if len(taskOutput.Tasks) == 0 {
		return "", "", fmt.Errorf("no tasks returned for ARN %s", taskARN)
	}

	task := taskOutput.Tasks[0]
	if task.TaskDefinitionArn == nil {
		return "", "", fmt.Errorf("task %s has no task definition ARN", taskARN)
	}

	// Describe the task definition to inspect container log config
	tdOutput, err := c.EcsClient.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: task.TaskDefinitionArn,
	})
	if err != nil {
		return "", "", fmt.Errorf("describe task definition: %w", err)
	}

	if tdOutput.TaskDefinition == nil {
		return "", "", fmt.Errorf("task definition not found for ARN %s", *task.TaskDefinitionArn)
	}

	// Find the container and its awslogs configuration
	var containerDef *ecsTypes.ContainerDefinition
	for i := range tdOutput.TaskDefinition.ContainerDefinitions {
		cd := &tdOutput.TaskDefinition.ContainerDefinitions[i]
		if cd.Name != nil && *cd.Name == containerName {
			containerDef = cd
			break
		}
	}

	if containerDef == nil {
		return "", "", fmt.Errorf("container %q not found in task definition %s", containerName, *task.TaskDefinitionArn)
	}

	if containerDef.LogConfiguration == nil {
		return "", "", fmt.Errorf("container %q has no log configuration", containerName)
	}

	if containerDef.LogConfiguration.LogDriver != ecsTypes.LogDriverAwslogs {
		return "", "", fmt.Errorf("container %q log driver is %s, expected awslogs", containerName, containerDef.LogConfiguration.LogDriver)
	}

	opts := containerDef.LogConfiguration.Options
	if opts == nil {
		return "", "", fmt.Errorf("container %q awslogs options are empty", containerName)
	}

	lg, ok := opts["awslogs-group"]
	if !ok {
		return "", "", fmt.Errorf("container %q awslogs-group option not set", containerName)
	}

	sp, ok := opts["awslogs-stream-prefix"]
	if !ok {
		return "", "", fmt.Errorf("container %q awslogs-stream-prefix option not set", containerName)
	}

	return lg, sp, nil
}

func (c *AWSClient) TailTaskLogs(ctx context.Context, taskARN, containerName string) error {
	// Get log group and stream prefix from the task definition
	logGroup, streamPrefix, err := c.GetLogConfiguration(ctx, taskARN, containerName)
	if err != nil {
		return fmt.Errorf("get log configuration: %w", err)
	}

	// Extract task ID from the task ARN (last path segment)
	parts := strings.Split(taskARN, "/")
	if len(parts) == 0 {
		return fmt.Errorf("invalid task ARN: %s", taskARN)
	}
	taskID := parts[len(parts)-1]

	// Build the log stream name: <prefix>/<containerName>/<taskID>
	streamName := fmt.Sprintf("%s/%s/%s", streamPrefix, containerName, taskID)

	// Shell out to: aws logs tail <logGroup> --log-stream-names <streamName> --follow
	args := []string{
		"logs",
		"tail",
		logGroup,
		"--log-stream-names",
		streamName,
		"--follow",
	}

	cmd := exec.CommandContext(ctx, "aws", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("aws logs tail failed: %w", err)
	}

	return nil
}

func (c *AWSClient) GetTaskInfo(ctx context.Context, taskARN string, containerName string) (string, error) {
	output, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   []string{taskARN},
	})
	if err != nil {
		return "", fmt.Errorf("describe tasks: %w", err)
	}

	if len(output.Tasks) == 0 {
		return "", fmt.Errorf("task not found: %s", taskARN)
	}

	task := output.Tasks[0]

	// Find the container
	var container *ecsTypes.Container
	for i := range task.Containers {
		if task.Containers[i].Name != nil && *task.Containers[i].Name == containerName {
			container = &task.Containers[i]
			break
		}
	}

	if container == nil {
		return "", fmt.Errorf("container %q not found in task", containerName)
	}

	// Get task definition for limits and port mappings
	var containerDef *ecsTypes.ContainerDefinition
	if task.TaskDefinitionArn != nil {
		tdOutput, err := c.EcsClient.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
			TaskDefinition: task.TaskDefinitionArn,
		})
		if err == nil && tdOutput.TaskDefinition != nil {
			for i := range tdOutput.TaskDefinition.ContainerDefinitions {
				cd := &tdOutput.TaskDefinition.ContainerDefinitions[i]
				if cd.Name != nil && *cd.Name == containerName {
					containerDef = cd
					break
				}
			}
		}
	}

	// Build info string
	var info strings.Builder
	info.WriteString("\n=== Task Information ===\n")
	info.WriteString(fmt.Sprintf("Task ARN: %s\n", *task.TaskArn))
	if task.LaunchType != "" {
		info.WriteString(fmt.Sprintf("Launch Type: %s\n", task.LaunchType))
	}
	if task.LastStatus != nil {
		info.WriteString(fmt.Sprintf("Last Status: %s\n", *task.LastStatus))
	}
	if task.DesiredStatus != nil {
		info.WriteString(fmt.Sprintf("Desired Status: %s\n", *task.DesiredStatus))
	}
	if task.HealthStatus != "" {
		info.WriteString(fmt.Sprintf("Task Health Status: %s\n", task.HealthStatus))
	}

	// Stopped Reason
	if task.StoppedReason != nil && *task.StoppedReason != "" {
		info.WriteString(fmt.Sprintf("Stopped Reason: %s\n", *task.StoppedReason))
	}

	// Calculate uptime from CreatedAt
	if task.CreatedAt != nil {
		uptime := time.Since(*task.CreatedAt)
		info.WriteString(fmt.Sprintf("Uptime: %s\n", formatDuration(uptime)))
	}

	info.WriteString(fmt.Sprintf("\n=== Container: %s ===\n", containerName))

	// CPU and Memory (actual usage)
	if container.Cpu != nil {
		info.WriteString(fmt.Sprintf("CPU (actual): %s\n", *container.Cpu))
	}
	if container.Memory != nil {
		info.WriteString(fmt.Sprintf("Memory (actual): %s MB\n", *container.Memory))
	}

	// CPU and Memory Limits (from task definition)
	if containerDef != nil {
		if containerDef.Cpu != 0 {
			info.WriteString(fmt.Sprintf("CPU (limit): %d\n", containerDef.Cpu))
		}
		if containerDef.Memory != nil && *containerDef.Memory != 0 {
			info.WriteString(fmt.Sprintf("Memory (limit): %d MB\n", *containerDef.Memory))
		}
	}

	// IP Address
	if container.NetworkInterfaces != nil && len(container.NetworkInterfaces) > 0 {
		ni := container.NetworkInterfaces[0]
		if ni.PrivateIpv4Address != nil {
			info.WriteString(fmt.Sprintf("IP Address: %s\n", *ni.PrivateIpv4Address))
		}
	}

	// Container Image
	if container.Image != nil {
		info.WriteString(fmt.Sprintf("Image: %s\n", *container.Image))
	}

	// Port Mappings
	if containerDef != nil && containerDef.PortMappings != nil && len(containerDef.PortMappings) > 0 {
		info.WriteString("Port Mappings:\n")
		for _, pm := range containerDef.PortMappings {
			if pm.ContainerPort != nil {
				hostPort := ""
				if pm.HostPort != nil {
					hostPort = fmt.Sprintf(":%d", *pm.HostPort)
				}
				protocol := "tcp"
				if pm.Protocol != "" {
					protocol = string(pm.Protocol)
				}
				info.WriteString(fmt.Sprintf("  %d%s (%s)\n", *pm.ContainerPort, hostPort, protocol))
			}
		}
	}

	// Container Health Status
	if container.HealthStatus != "" {
		info.WriteString(fmt.Sprintf("Container Health Status: %s\n", container.HealthStatus))
	}

	// Last Status
	if container.LastStatus != nil {
		info.WriteString(fmt.Sprintf("Container Last Status: %s\n", *container.LastStatus))
	}

	// Container Exit Code
	if container.ExitCode != nil {
		info.WriteString(fmt.Sprintf("Exit Code: %d\n", *container.ExitCode))
	}

	// Mount Points (volumes)
	if containerDef != nil && containerDef.MountPoints != nil && len(containerDef.MountPoints) > 0 {
		info.WriteString("Mount Points:\n")
		for _, mp := range containerDef.MountPoints {
			if mp.SourceVolume != nil && mp.ContainerPath != nil {
				readOnly := ""
				if mp.ReadOnly != nil && *mp.ReadOnly {
					readOnly = " (read-only)"
				}
				info.WriteString(fmt.Sprintf("  %s -> %s%s\n", *mp.SourceVolume, *mp.ContainerPath, readOnly))
			}
		}
	}

	// Log Stream Info
	if containerDef != nil && containerDef.LogConfiguration != nil {
		info.WriteString("\n=== Logging ===\n")
		info.WriteString(fmt.Sprintf("Log Driver: %s\n", containerDef.LogConfiguration.LogDriver))
		if containerDef.LogConfiguration.Options != nil {
			opts := containerDef.LogConfiguration.Options
			if logGroup, ok := opts["awslogs-group"]; ok {
				info.WriteString(fmt.Sprintf("Log Group: %s\n", logGroup))
			}
			if streamPrefix, ok := opts["awslogs-stream-prefix"]; ok {
				info.WriteString(fmt.Sprintf("Stream Prefix: %s\n", streamPrefix))
			}
			if region, ok := opts["awslogs-region"]; ok {
				info.WriteString(fmt.Sprintf("Region: %s\n", region))
			}
		}
		// Build and display the actual stream name
		if task.TaskDefinitionArn != nil {
			parts := strings.Split(taskARN, "/")
			if len(parts) > 0 {
				taskID := parts[len(parts)-1]
				if opts, ok := containerDef.LogConfiguration.Options["awslogs-stream-prefix"]; ok {
					streamName := fmt.Sprintf("%s/%s/%s", opts, containerName, taskID)
					info.WriteString(fmt.Sprintf("Log Stream Name: %s\n", streamName))
				}
			}
		}
	}

	// Task-level CPU and Memory (limits)
	info.WriteString("\n=== Task Capacity ===\n")
	if task.Cpu != nil {
		info.WriteString(fmt.Sprintf("Task CPU (desired): %s\n", *task.Cpu))
	}
	if task.Memory != nil {
		info.WriteString(fmt.Sprintf("Task Memory (desired): %s MB\n", *task.Memory))
	}

	// Count actual vs desired containers
	info.WriteString(fmt.Sprintf("Containers (running/desired): %d/%d\n", len(task.Containers), len(task.Containers)))

	// Environment Variables
	if containerDef != nil && containerDef.Environment != nil && len(containerDef.Environment) > 0 {
		info.WriteString("\n=== Environment Variables ===\n")
		for _, env := range containerDef.Environment {
			if env.Name != nil && env.Value != nil {
				info.WriteString(fmt.Sprintf("%s=%s\n", *env.Name, *env.Value))
			}
		}
	}

	info.WriteString("\n")

	return info.String(), nil
}

func formatDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm %ds", days, hours, minutes, seconds)
	} else if hours > 0 {
		return fmt.Sprintf("%dh %dm %ds", hours, minutes, seconds)
	} else if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}

func (c *AWSClient) GetTaskHistory(ctx context.Context, serviceARN string, limit int) (string, error) {
	// List all tasks (including stopped ones) for the service
	limitPtr := int32(limit)
	output, err := c.EcsClient.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:       &c.SelectedClusterARN,
		ServiceName:   &serviceARN,
		DesiredStatus: ecsTypes.DesiredStatusStopped, // Get stopped tasks
		MaxResults:    &limitPtr,
	})
	if err != nil {
		return "", fmt.Errorf("list tasks: %w", err)
	}

	stoppedTasks := output.TaskArns

	// Also get running tasks
	output, err = c.EcsClient.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:     &c.SelectedClusterARN,
		ServiceName: &serviceARN,
		MaxResults:  &limitPtr,
	})
	if err != nil {
		return "", fmt.Errorf("list running tasks: %w", err)
	}

	allTasks := append(output.TaskArns, stoppedTasks...)
	if len(allTasks) == 0 {
		return "No tasks found for this service\n", nil
	}

	// Limit to specified number
	if len(allTasks) > limit {
		allTasks = allTasks[:limit]
	}

	// Describe all tasks to get details
	describeOutput, err := c.EcsClient.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &c.SelectedClusterARN,
		Tasks:   allTasks,
	})
	if err != nil {
		return "", fmt.Errorf("describe tasks: %w", err)
	}

	var result strings.Builder
	result.WriteString("\n=== Recent Task History ===\n\n")

	for i, task := range describeOutput.Tasks {
		taskID := extractTaskId(*task.TaskArn)
		lastStatus := "UNKNOWN"
		if task.LastStatus != nil {
			lastStatus = *task.LastStatus
		}

		uptime := ""
		if task.CreatedAt != nil {
			if task.StoppedAt != nil {
				duration := task.StoppedAt.Sub(*task.CreatedAt)
				uptime = formatDuration(duration)
			} else {
				uptime = formatDuration(time.Since(*task.CreatedAt))
			}
		}

		exitCode := ""
		if len(task.Containers) > 0 && task.Containers[0].ExitCode != nil {
			exitCode = fmt.Sprintf(" | Exit: %d", *task.Containers[0].ExitCode)
		}

		stoppedReason := ""
		if task.StoppedReason != nil && *task.StoppedReason != "" {
			stoppedReason = fmt.Sprintf(" | Reason: %s", *task.StoppedReason)
		}

		result.WriteString(fmt.Sprintf("[%d] %s\n", i+1, taskID))
		result.WriteString(fmt.Sprintf("    Status: %s | Uptime: %s%s%s\n", lastStatus, uptime, exitCode, stoppedReason))

		if task.CreatedAt != nil {
			result.WriteString(fmt.Sprintf("    Created: %s\n", task.CreatedAt.Format(time.RFC3339)))
		}
		result.WriteString("\n")
	}

	return result.String(), nil
}

func (c *AWSClient) RestartTask(ctx context.Context, taskARN string) error {
	// Stop the task
	_, err := c.EcsClient.StopTask(ctx, &ecs.StopTaskInput{
		Cluster: &c.SelectedClusterARN,
		Task:    &taskARN,
		Reason:  stringPtr("Restarting task via clustercli"),
	})
	if err != nil {
		return fmt.Errorf("stop task failed: %w", err)
	}

	return nil
}

func stringPtr(s string) *string {
	return &s
}
