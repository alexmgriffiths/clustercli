package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/alexmgriffiths/clustercli/lib/aws"
	"github.com/manifoldco/promptui"
)

const BackOption = "⬅ Back"

func extractARN(displayText string) string {
	// Extract the ARN from display text like "arn:aws:ecs:... (X tasks)"
	parts := strings.Split(displayText, " (")
	if len(parts) > 0 {
		return parts[0]
	}
	return displayText
}

func extractContainerName(displayText string) string {
	// Extract the container name from display text like "container-name [HEALTHY]"
	parts := strings.Split(displayText, " [")
	if len(parts) > 0 {
		return parts[0]
	}
	return displayText
}

func isBackOption(option string) bool {
	return option == BackOption
}

func main() {
	awsClient := aws.NewAWSClient()

	for {
		if !selectCluster(awsClient) {
			break
		}
	}
}

func selectCluster(awsClient *aws.AWSClient) bool {
	clusters, err := awsClient.ListClusters(context.Background())
	if err != nil {
		fmt.Printf("Failed to list clusters: %v\n", err)
		return false
	}

	prompt := promptui.Select{
		Label: "Select cluster",
		Items: clusters,
	}
	_, result, err := prompt.Run()
	if err != nil {
		return false // ESC or error
	}
	awsClient.SetSelectedCluster(result)

	selectService(awsClient)
	return true
}

func selectService(awsClient *aws.AWSClient) {
	displayServices, err := awsClient.GetServiceDisplay(context.Background())
	if err != nil {
		fmt.Printf("Failed to get services: %v\n", err)
		return
	}

	items := append([]string{BackOption}, displayServices...)

	for {
		servicePrompt := promptui.Select{
			Label: "Select service",
			Items: items,
		}
		_, serviceResult, err := servicePrompt.Run()
		if err != nil {
			return // ESC
		}

		if isBackOption(serviceResult) {
			return
		}

		serviceARN := extractARN(serviceResult)
		selectServiceAction(awsClient, serviceARN)
	}
}

func selectServiceAction(awsClient *aws.AWSClient, serviceARN string) {
	actions := []string{BackOption, "View Task", "Task History", "Restart Task"}

	for {
		serviceActionPrompt := promptui.Select{
			Label: "Select action",
			Items: actions,
		}
		_, serviceAction, err := serviceActionPrompt.Run()
		if err != nil {
			return
		}

		if isBackOption(serviceAction) {
			return
		}

		if serviceAction == "Task History" {
			history, err := awsClient.GetTaskHistory(context.Background(), serviceARN, 10)
			if err != nil {
				fmt.Printf("Failed to get task history: %v\n", err)
				continue
			}
			fmt.Print(history)
			return
		}

		if serviceAction == "Restart Task" {
			if !selectAndRestartTask(awsClient, serviceARN) {
				return
			}
			continue
		}

		if serviceAction == "View Task" {
			selectTask(awsClient, serviceARN)
			continue
		}
	}
}

func selectAndRestartTask(awsClient *aws.AWSClient, serviceARN string) bool {
	displayTasks, err := awsClient.GetTasksDisplay(context.Background(), serviceARN)
	if err != nil {
		fmt.Printf("Failed to get tasks: %v\n", err)
		return false
	}

	items := append([]string{BackOption}, displayTasks...)

	tasksPrompt := promptui.Select{
		Label: "Select task to restart",
		Items: items,
	}
	_, taskResult, err := tasksPrompt.Run()
	if err != nil {
		return false
	}

	if isBackOption(taskResult) {
		return false
	}

	taskARN := buildTaskARN(serviceARN, taskResult)

	err = awsClient.RestartTask(context.Background(), taskARN)
	if err != nil {
		fmt.Printf("Failed to restart task: %v\n", err)
		return false
	}
	fmt.Printf("Task %s is being restarted...\n", taskResult)
	return true
}

func selectTask(awsClient *aws.AWSClient, serviceARN string) {
	displayTasks, err := awsClient.GetTasksDisplay(context.Background(), serviceARN)
	if err != nil {
		fmt.Printf("Failed to get tasks: %v\n", err)
		return
	}

	items := append([]string{BackOption}, displayTasks...)

	for {
		tasksPrompt := promptui.Select{
			Label: "Select task",
			Items: items,
		}
		_, taskResult, err := tasksPrompt.Run()
		if err != nil {
			return
		}

		if isBackOption(taskResult) {
			return
		}

		taskARN := buildTaskARN(serviceARN, taskResult)
		selectContainer(awsClient, taskARN)
	}
}

func selectContainer(awsClient *aws.AWSClient, taskARN string) {
	displayContainers, err := awsClient.GetContainersDisplay(context.Background(), taskARN)
	if err != nil {
		fmt.Printf("Failed to get containers: %v\n", err)
		return
	}

	items := append([]string{BackOption}, displayContainers...)

	for {
		containerPrompt := promptui.Select{
			Label: "Select container",
			Items: items,
		}
		_, containerResult, err := containerPrompt.Run()
		if err != nil {
			return
		}

		if isBackOption(containerResult) {
			return
		}

		containerName := extractContainerName(containerResult)
		selectContainerAction(awsClient, taskARN, containerName)
	}
}

func selectContainerAction(awsClient *aws.AWSClient, taskARN string, containerName string) {
	actions := []string{BackOption, "Info", "Exec", "Logs"}

	for {
		actionPrompt := promptui.Select{
			Label: "Select action",
			Items: actions,
		}
		_, actionResult, err := actionPrompt.Run()
		if err != nil {
			return
		}

		if isBackOption(actionResult) {
			return
		}

		if actionResult == "Info" {
			info, err := awsClient.GetTaskInfo(context.Background(), taskARN, containerName)
			if err != nil {
				fmt.Printf("Failed to get task info: %v\n", err)
				continue
			}
			fmt.Print(info)
			return
		}

		if actionResult == "Logs" {
			awsClient.TailTaskLogs(context.Background(), taskARN, containerName)
			return
		}

		if actionResult == "Exec" {
			awsClient.ExecIntoContainer(context.Background(), taskARN, containerName)
			return
		}
	}
}

func buildTaskARN(serviceARN string, taskDisplay string) string {
	// Extract cluster and region from service ARN
	// Service ARN format: arn:aws:ecs:region:account:service/cluster-name/service-name
	parts := strings.Split(serviceARN, ":")
	if len(parts) < 6 {
		return ""
	}
	region := parts[3]
	account := parts[4]
	clusterPart := strings.Split(serviceARN, "/")
	if len(clusterPart) < 2 {
		return ""
	}
	clusterName := clusterPart[len(clusterPart)-2]

	// Task display format: "task-id (X containers) [HEALTH]"
	taskID := strings.Split(taskDisplay, " (")[0]

	// Build task ARN: arn:aws:ecs:region:account:task/cluster-name/task-id
	return fmt.Sprintf("arn:aws:ecs:%s:%s:task/%s/%s", region, account, clusterName, taskID)
}
