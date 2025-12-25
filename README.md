# AWS Cost Allocation Tags Script

A Go CLI tool that queries AWS Cost Explorer to analyze and report costs grouped by cost allocation tags. Reports are sent to Slack and ClickUp.

## Features

- **Daily Cost**: Total AWS cost for the previous day
- **Monthly Cost**: Total AWS cost for the current month
- **Monthly Forecast**: Predicted cost for the remainder of the month
- **Cost by Tag**: Group daily costs by custom cost allocation tags
- **Cost by Tag + Service**: 2D grouping by tag and AWS service
- **Cost by Two Tags**: 2D grouping by two custom tags (e.g., environment and application)

## Prerequisites

- Go 1.20+
- AWS credentials configured (via environment variables, shared credentials file, or IAM role)
- AWS Cost Explorer API access enabled on your account
- Cost allocation tags activated in AWS Billing Console

## Installation

```bash
git clone https://github.com/mnmozi/cost-allocation-tags-script.git
cd cost-allocation-tags-script
go build -o cost-allocation-tags-script
```

## Usage

```bash
./cost-allocation-tags-script -a <AWS_ACCOUNT_ID> [-c <SLACK_CHANNEL>] [TAG1] [TAG2]
```

### Flags

| Flag | Required | Description |
|------|----------|-------------|
| `-a` | Yes | AWS Account ID to query costs for |
| `-c` | No | Slack channel name to post results |

### Arguments

| Argument | Description |
|----------|-------------|
| `TAG1` | First cost allocation tag name (e.g., `Environment`) |
| `TAG2` | Second cost allocation tag name (e.g., `Application`) |

### Examples

```bash
# Basic usage with one tag
./cost-allocation-tags-script -a 123456789012 Environment

# With two tags for 2D grouping
./cost-allocation-tags-script -a 123456789012 Environment Application

# With Slack notification
./cost-allocation-tags-script -a 123456789012 -c cost-alerts Environment Application
```

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `SLACKURL` | No | Slack webhook URL for notifications |
| `WORKSPACE_ID` | No | ClickUp workspace ID |
| `CHANNEL_ID` | No | ClickUp channel ID |
| `CLICKUP_TOKEN` | No | ClickUp API token |

## AWS IAM Permissions

The script requires the following IAM permissions:

```json
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Effect": "Allow",
            "Action": [
                "ce:GetCostAndUsage",
                "ce:GetCostForecast"
            ],
            "Resource": "*"
        }
    ]
}
```

## Output

Results are displayed in tabular format and sent to:
- **Console**: Always printed to stdout
- **Slack**: If `SLACKURL` environment variable is set
- **ClickUp**: If ClickUp environment variables are configured

### Sample Output

```
Total Cost for 2024-01-15 is 142.35
cost in January is 2156.78
forecast from 2024-01-17 till 2024-01-31 is 1523.45

prod     89.50
staging  32.40
dev      20.45
```

## Notes

- Cost data has a 2-day lag from AWS, so the script queries data from 2 days ago
- Only "Usage" record types are included (refunds and other adjustments are excluded)
- Tags with no value are displayed as "No tags"

## Deployment

### Build

```bash
# Linux
env GOOS=linux GOARCH=amd64 go build -o cost-allocation-tags-script

# macOS (Apple Silicon)
env GOOS=darwin GOARCH=arm64 go build -o cost-allocation-tags-script
```

### Deploy to Server

```bash
scp ./cost-allocation-tags-script user@your-server:/opt/scripts/
chmod +x /opt/scripts/cost-allocation-tags-script
```

### Cron Setup

Run daily at 8 AM:

```
0 8 * * * /opt/scripts/cost-allocation-tags-script -a 123456789012 Environment Application >> /var/log/cost-report.log 2>&1
```
