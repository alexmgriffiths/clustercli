# ClusterCLI

A CLI tool for managing AWS ECS tasks without leaving the terminal.

## Features

- **View Services** - See services with running task counts
- **Task History** - View recent tasks with status, uptime, exit codes, and stop reasons
- **Restart Tasks** - Force redeploy a task
- **Task Info** - Detailed container information (CPU, memory, IP, image, ports, logs, environment variables, uptime, etc.)
- **Logs** - Tail CloudWatch logs from containers
- **Exec** - Interactive shell into containers
- **Navigation** - Press ESC or select "⬅ Back" to navigate back through menus

## Prerequisites

- AWS CLI v2 configured with credentials
- AWS Session Manager Plugin (required for Exec)

## Installation

### Option 1: Install from Source (requires Go 1.21+)

```bash
go install github.com/alexmgriffiths/clustercli/cmd/clustercli@latest
clustercli
```

### Option 2: Build Locally

```bash
git clone https://github.com/alexmgriffiths/clustercli.git
cd clustercli
go build -o clustercli ./cmd/clustercli
./clustercli
```

### Option 3: Run Directly

```bash
git clone https://github.com/alexmgriffiths/clustercli.git
cd clustercli
go run ./cmd/clustercli
```

## Setup

### 1. Install AWS Session Manager Plugin

**macOS:**

```bash
brew install session-manager-plugin
```

**Linux:**

```bash
curl "https://s3.amazonaws.com/session-manager-downloads/plugin/latest/ubuntu_64bit/session-manager-plugin.deb" -o "session-manager-plugin.deb"
sudo dpkg -i session-manager-plugin.deb
```

**Other platforms:** See [AWS docs](https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager-working-with-install-plugin.html)

### 2. Set AWS Credentials

Ensure your AWS credentials are configured. Either:

- Use `aws configure` to set up credentials interactively
- Set `AWS_PROFILE` environment variable: `export AWS_PROFILE=your-profile`

### 3. Build and Run

```bash
go build -o clustercli ./cmd/bin/main.go
./clustercli
```

Or run directly:

```bash
go run ./cmd/bin/main.go
```

## IAM Permissions Required

Your AWS user/role needs:

- `ecs:ListClusters`
- `ecs:ListServices`
- `ecs:ListTasks`
- `ecs:DescribeTasks`
- `ecs:DescribeTaskDefinition`
- `ecs:StopTask`
- `ecs:ExecuteCommand` (for exec)
- `logs:*` (for logs)

## Usage

1. Select a cluster
2. Select a service
3. Choose an action:
   - **View Task** - Browse and inspect specific tasks
   - **Task History** - See recent tasks
   - **Restart Task** - Force redeploy a task
4. Navigate through menus with arrow keys, select with Enter, go back with ESC

## License

MIT
