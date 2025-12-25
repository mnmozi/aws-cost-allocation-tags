package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/slack-go/slack"
)

var client *costexplorer.Client
var ACCOUNT_ID string

// TODO: fix the variables names, make the names of the tags as an input to the script and the account number, make a genaric function for all the methods with 2 grouping.

func getDailyMonthlyPeriod(period bool) (string, string) {
	// if true return daily
	if period {
		now := time.Now()

		// Get the first day of the current month
		firstDay := time.Date(now.Year(), now.Month(), now.Day()-2, 0, 0, 0, 0, now.Location())

		// Get the last day of the current month
		lastDay := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, now.Location())

		// Format the dates as desired
		firstDayFormatted := firstDay.Format("2006-01-02")
		lastDayFormatted := lastDay.Format("2006-01-02")
		return firstDayFormatted, lastDayFormatted
	} else {
		now := time.Now()

		// Get the first day of the current month
		firstDay := time.Date(now.Year(), now.Month(), now.Day()-2, 0, 0, 0, 0, now.Location())
		firstDay = time.Date(firstDay.Year(), firstDay.Month(), 1, 0, 0, 0, 0, now.Location())
		// Get the last day of the current month
		lastDay := firstDay.AddDate(0, 1, -1)

		// Format the dates as desired
		firstDayFormatted := firstDay.Format("2006-01-02")
		lastDayFormatted := lastDay.Format("2006-01-02")
		return firstDayFormatted, lastDayFormatted
	}
}

type SlackRequestBody struct {
	GetDailyCost                     string `json:"GetDailyCost"`
	GetMonthlyCost                   string `json:"GetMonthlyCost"`
	GetMonthlyForcast                string `json:"GetMonthlyForcast"`
	GetDailyCostGroupedByEnv         string `json:"GetDailyCostGroupedByEnv"`
	GetDailyCostGroupedByEnvService  string `json:"getDailyCostGroupedByEnvService"`
	GetDailyCostGroupedByApplication string `json:"GetDailyCostGroupedByApplication"`
	GetDailyCostGroupedByEnvProject  string `json:"GetDailyCostGroupedByEnvProject"`
	// GetDailyCostGroupedByEnvProjectAndComponent string `json:"GetDailyCostGroupedByEnvProjectAndComponent"`
}

func HandleRequest(ctx context.Context, slackURL, slackChannel string, args []string) {
	// TODO: for the number of args passed only run
	getDailyCost := getDailyCost(ctx)
	getMonthlyCost := getMonthlyCost(ctx)
	getMonthlyForcast := getMonthlyForcast(ctx)
	var getDailyCostGroupedByEnvOutput string
	var getDailyCostGroupedByApplicationOutput string
	var getDailyCostGroupedByEnvProjectOutput string
	var getDailyCostGroupedByEnvServiceOutput string

	if len(args) >= 1 {
		getDailyCostGroupedByEnvOutput = getDailyCostGroupedByEnv(ctx, args[0])
		getDailyCostGroupedByEnvServiceOutput = getDailyCostGroupedByEnvService(ctx, args[0])
	}
	if len(args) >= 2 {
		getDailyCostGroupedByApplicationOutput = getDailyCostGroupedByApplication(ctx, args[1])
		getDailyCostGroupedByEnvProjectOutput = getDailyCostGroupedByEnvProject(ctx, args[0], args[1])
	}

	// getDailyCostGroupedByEnvProjectAndComponent := getDailyCostGroupedByEnvProjectAndComponent(ctx)
	SlackRequestBody := SlackRequestBody{
		GetDailyCost:                     getDailyCost,
		GetMonthlyCost:                   getMonthlyCost,
		GetMonthlyForcast:                getMonthlyForcast,
		GetDailyCostGroupedByEnvService:  getDailyCostGroupedByEnvServiceOutput,
		GetDailyCostGroupedByEnv:         getDailyCostGroupedByEnvOutput,
		GetDailyCostGroupedByApplication: getDailyCostGroupedByApplicationOutput,
		GetDailyCostGroupedByEnvProject:  getDailyCostGroupedByEnvProjectOutput,
		// GetDailyCostGroupedByEnvProjectAndComponent: getDailyCostGroupedByEnvProjectAndComponent,
	}
	if slackURL != "" {
		SendSlackNotification(SlackRequestBody, slackURL, slackChannel)
	}
	SendClickUpMessage(
		os.Getenv("WORKSPACE_ID"),
		os.Getenv("CHANNEL_ID"),
		os.Getenv("CLICKUP_TOKEN"),
		formatClickUpMessage(SlackRequestBody),
	)
}
func formatClickUpMessage(msg SlackRequestBody) string {
	return fmt.Sprintf(
		"✅ *AWS Cost Report for %s*\n\nDaily Cost:\n%s\n\nMonthly Cost:\n%s\n\nForecast:\n%s\n\nGrouped by Env:\n%s\n\nGrouped by Env + Service:\n%s\n\nGrouped by Application:\n%s\n\nGrouped by Env + Project:\n%s\n",
		ACCOUNT_ID,
		msg.GetDailyCost,
		msg.GetMonthlyCost,
		msg.GetMonthlyForcast,
		msg.GetDailyCostGroupedByEnv,
		msg.GetDailyCostGroupedByEnvService,
		msg.GetDailyCostGroupedByApplication,
		msg.GetDailyCostGroupedByEnvProject,
	)
}

func SendSlackNotification(msg SlackRequestBody, slackURL string, slackChannel string) error {
	output := msg.GetDailyCost + "\n\n" + msg.GetDailyCostGroupedByEnv + "\n" + msg.GetMonthlyCost + "\n\n" + msg.GetMonthlyForcast + "\n\n" + msg.GetDailyCostGroupedByEnvService + "\n" + msg.GetDailyCostGroupedByApplication + "\n" + msg.GetDailyCostGroupedByEnvProject + "\n" // + msg.GetDailyCostGroupedByEnvProjectAndComponent
	message := slack.WebhookMessage{
		Text:      "*AWS " + ACCOUNT_ID + " account cost*",
		Channel:   slackChannel,
		Username:  "AWS Cost Monitor",
		IconEmoji: ":money_with_wings:",
		Attachments: []slack.Attachment{
			{
				Text:  "```" + output + "```",
				Color: "#8697db",
			},
		},
	}
	webhookUrl := slackURL
	slackBody, _ := json.Marshal(message)

	req, err := http.NewRequest(http.MethodPost, webhookUrl, bytes.NewBuffer(slackBody))
	if err != nil {
		return err
	}

	req.Header.Add("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		}}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}

	buf := new(bytes.Buffer)
	buf.ReadFrom(resp.Body)
	if buf.String() != "ok" {
		return errors.New("non-ok response returned from slack")
	}
	return nil
}

func getDailyCost(ctx context.Context) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}

	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}

	total := getCostAndUsageOutput.ResultsByTime[0].Total["UnblendedCost"].Amount
	floatValue, _ := strconv.ParseFloat(*total, 64)
	output := fmt.Sprintf("Total Cost for %v is %0.2f", firstDayFormatted, floatValue)
	fmt.Println(output)
	return output
}

func getMonthlyCost(ctx context.Context) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(false)
	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}

	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "MONTHLY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}
	total := getCostAndUsageOutput.ResultsByTime[0].Total["UnblendedCost"].Amount
	floatValue, _ := strconv.ParseFloat(*total, 64)

	currentDate, _ := time.Parse("2006-01-02", lastDayFormatted)
	output := fmt.Sprintf("cost in %v is %0.2f", currentDate.Month(), floatValue)
	fmt.Println(output)
	return output
}

func IsLastDayOfMonth(t time.Time) bool {
	tomorrow := t.AddDate(0, 0, 1)
	return tomorrow.Month() != t.Month()
}

func getMonthlyForcast(ctx context.Context) string {
	now := time.Now()

	// Get the first day of the current month
	firstDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	if IsLastDayOfMonth(firstDay) {
		firstDay = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	}

	// Get the last day of the current month
	lastDay := time.Date(now.Year(), firstDay.Month()+1, 0, 0, 0, 0, 0, time.UTC)

	// Format the dates as desired
	firstDayFormatted := firstDay.Format("2006-01-02")
	lastDayFormatted := lastDay.Format("2006-01-02")
	// firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(false)
	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}

	getCostAndUsageInput := costexplorer.GetCostForecastInput{
		Granularity: "DAILY",
		Metric:      "UNBLENDED_COST",
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
	}
	getCostForecastOutput, err := client.GetCostForecast(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}
	total := getCostForecastOutput.Total.Amount
	floatValue, _ := strconv.ParseFloat(*total, 64)
	output := fmt.Sprintf("forecast from %v till %v is %0.2f", firstDayFormatted, lastDayFormatted, floatValue)
	fmt.Println(output)
	return output
}

func getDailyCostGroupedByEnv(ctx context.Context, tag string) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}
	tagName := tag
	groupBy := []types.GroupDefinition{
		{
			Key:  &tagName,
			Type: "TAG",
		},
	}
	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
		GroupBy:     groupBy,
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}

	groups := getCostAndUsageOutput.ResultsByTime[0].Groups
	// Sort the groups descending based on the cost
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount

		// Convert the Amount values to float64 for comparison
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)

		return value1 > value2
	})
	// make a map for the results to form the table

	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 0, 1, ' ', 0)
	for i, group := range groups {
		floatValue, _ := strconv.ParseFloat(*groups[i].Metrics["UnblendedCost"].Amount, 64)
		environmentTagValue := strings.Split(group.Keys[0], "$")
		environment := environmentTagValue[1]
		if len(environment) == 0 {
			environment = "No tags"
		}
		fmt.Fprintf(w, "%v\t%0.2f\t\n", environment, floatValue)
	}
	w.Flush()
	// Save the tabwriter output to a string
	output := sb.String()
	if err != nil {
		log.Println(err)
	}
	fmt.Printf("Cost for each env in %v is \n%v", firstDayFormatted, output)
	return output
}

func getDailyCostGroupedByApplication(ctx context.Context, tag string) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}
	tagName := tag

	groupBy := []types.GroupDefinition{
		{
			Key:  &tagName,
			Type: "TAG",
		},
	}
	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
		GroupBy:     groupBy,
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}

	groups := getCostAndUsageOutput.ResultsByTime[0].Groups
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)
		// Convert the Amount values to float64 for comparison
		return value1 > value2
	})
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 1, 1, 1, ' ', 0)
	fmt.Fprintln(w, "Application\ttotal\t")
	for _, group := range groups {
		// amount, _ := strconv.ParseFloat(*group.Metrics["UnblendedCost"].Amount, 64)
		floatValue, _ := strconv.ParseFloat(*group.Metrics["UnblendedCost"].Amount, 64)
		environmentTagValue := strings.Split(group.Keys[0], "$")
		environment := environmentTagValue[1]
		if len(environment) == 0 {
			environment = "No tags"
		}
		fmt.Fprintf(w, "%v\t%0.2f\t\n", environment, floatValue)
	}

	w.Flush()

	// Save the tabwriter output to a string
	output := sb.String()
	fmt.Println(output)
	if err != nil {
		log.Println(err)
	}
	return output
}

func getDailyCostGroupedByEnvService(ctx context.Context, tag string) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}
	tagName := tag
	dimention := "SERVICE"
	groupBy := []types.GroupDefinition{
		{
			Type: "DIMENSION",
			Key:  &dimention,
		},
		{
			Key:  &tagName,
			Type: "TAG",
		},
	}
	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
		GroupBy:     groupBy,
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}
	// var data map[string]map[string]string
	data := make(map[string]map[string]string)
	groups := getCostAndUsageOutput.ResultsByTime[0].Groups
	environments := make([]string, 0)
	applications := make([]string, 0)
	// Sort the groups descending based on the cost
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount

		// Convert the Amount values to float64 for comparison
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)

		return value1 > value2
	})
	// make a map for the results to form the table
	for _, group := range groups {

		projectTagValue := strings.Split(group.Keys[1], "$")

		environment := group.Keys[0]
		project := projectTagValue[1]
		if len(environment) == 0 {
			environment = "No tags"
		}
		if len(project) == 0 {
			project = "No tags"
		}

		_, exists := data[environment]
		if !exists {
			data[environment] = make(map[string]string)
			environments = append(environments, environment)
		}
		exists = false
		for _, a := range applications {
			if a == project {
				exists = true
			}
		}
		if !exists {
			applications = append(applications, project)
		}
		data[environment][project] = *group.Metrics["UnblendedCost"].Amount
	}
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)
		// Convert the Amount values to float64 for comparison
		return value1 > value2
	})
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 0, 1, ' ', 0)

	fmt.Fprintf(w, "service\\env\t")
	for _, app := range applications {
		fmt.Fprintf(w, "%s\t", app)
	}

	fmt.Fprintln(w)
	for _, env := range environments {
		fmt.Fprintf(w, "%s\t", env)
		for _, app := range applications {
			value := data[env][app]
			floatValue, _ := strconv.ParseFloat(value, 64)
			fmt.Fprintf(w, "%0.2f$\t", floatValue)
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	// Save the tabwriter output to a string
	output := sb.String()
	fmt.Println(output)
	if err != nil {
		log.Println(err)
	}
	return output
}

func getDailyCostGroupedByEnvProject(ctx context.Context, firstTag, secondTag string) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}

	groupBy := []types.GroupDefinition{
		{
			Key:  &firstTag,
			Type: "TAG",
		},
		{
			Key:  &secondTag,
			Type: "TAG",
		},
	}
	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
		GroupBy:     groupBy,
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}
	// var data map[string]map[string]string
	data := make(map[string]map[string]string)
	groups := getCostAndUsageOutput.ResultsByTime[0].Groups
	environments := make([]string, 0)
	applications := make([]string, 0)
	// Sort the groups descending based on the cost
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount

		// Convert the Amount values to float64 for comparison
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)

		return value1 > value2
	})
	// make a map for the results to form the table
	for _, group := range groups {

		environmentTagValue := strings.Split(group.Keys[0], "$")
		projectTagValue := strings.Split(group.Keys[1], "$")

		environment := environmentTagValue[1]
		project := projectTagValue[1]
		if len(environment) == 0 {
			environment = "No tags"
		}
		if len(project) == 0 {
			project = "No tags"
		}

		_, exists := data[environment]
		if !exists {
			data[environment] = make(map[string]string)
			environments = append(environments, environment)
		}
		exists = false
		for _, a := range applications {
			if a == project {
				exists = true
			}
		}
		if !exists {
			applications = append(applications, project)
		}
		data[environment][project] = *group.Metrics["UnblendedCost"].Amount
	}
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)
		// Convert the Amount values to float64 for comparison
		return value1 > value2
	})
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 0, 1, ' ', 0)

	fmt.Fprintf(w, "App\\env\t")
	for _, app := range environments {
		fmt.Fprintf(w, "%s\t", app)
	}

	fmt.Fprintln(w)
	for _, env := range applications {
		fmt.Fprintf(w, "%s\t", env)
		for _, app := range environments {
			value := data[app][env]
			floatValue, _ := strconv.ParseFloat(value, 64)
			fmt.Fprintf(w, "%0.2f$\t", floatValue)
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	// Save the tabwriter output to a string
	output := sb.String()
	fmt.Println(output)
	if err != nil {
		log.Println(err)
	}
	return output
}

func getDailyCostGroupedByEnvProjectAndComponent(ctx context.Context, firstTag, secondTag string) string {
	firstDayFormatted, lastDayFormatted := getDailyMonthlyPeriod(true)

	filters := types.Expression{

		And: []types.Expression{
			{
				Dimensions: &types.DimensionValues{
					Key:    "LINKED_ACCOUNT",
					Values: []string{ACCOUNT_ID},
				},
			},
			{
				Dimensions: &types.DimensionValues{
					Key:    "RECORD_TYPE",
					Values: []string{"Usage"},
				},
			},
		},
	}

	groupBy := []types.GroupDefinition{
		{
			Key:  &firstTag,
			Type: "TAG",
		},
		{
			Key:  &secondTag,
			Type: "TAG",
		},
	}
	getCostAndUsageInput := costexplorer.GetCostAndUsageInput{
		Granularity: "DAILY",
		Metrics:     []string{"UNBLENDED_COST"},
		Filter:      &filters,
		TimePeriod:  &types.DateInterval{Start: &firstDayFormatted, End: &lastDayFormatted},
		GroupBy:     groupBy,
	}
	getCostAndUsageOutput, err := client.GetCostAndUsage(ctx, &getCostAndUsageInput)
	if err != nil {
		log.Println(err)
	}
	// var data map[string]map[string]string
	data := make(map[string]map[string]string)
	groups := getCostAndUsageOutput.ResultsByTime[0].Groups
	environments := make([]string, 0)
	applications := make([]string, 0)
	// Sort the groups descending based on the cost
	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount

		// Convert the Amount values to float64 for comparison
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)

		return value1 > value2
	})
	// make a map for the results to form the table

	sort.Slice(groups, func(i, j int) bool {
		metric1AmountI := groups[i].Metrics["UnblendedCost"].Amount
		metric1AmountJ := groups[j].Metrics["UnblendedCost"].Amount
		value1, _ := strconv.ParseFloat(*metric1AmountI, 32)
		value2, _ := strconv.ParseFloat(*metric1AmountJ, 32)
		// Convert the Amount values to float64 for comparison
		return value1 > value2
	})

	for _, group := range groups {
		environmentTagValue := strings.Split(group.Keys[0], "$")
		projectTagValue := strings.Split(group.Keys[1], "$")

		environment := environmentTagValue[1]
		project := projectTagValue[1]
		if len(environment) == 0 {
			environment = "No tags"
		}
		if len(project) == 0 {
			project = "No tags"
		}

		_, exists := data[environment]
		if !exists && len(environments) < 7 {
			data[environment] = make(map[string]string)
			environments = append(environments, environment)
		}
		exists = false
		for _, a := range applications {
			if a == project {
				exists = true
			}
		}
		if !exists {
			applications = append(applications, project)
		}
		if len(environments) < 7 {

			data[environment][project] = *group.Metrics["UnblendedCost"].Amount
		}
	}
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 0, 1, ' ', 0)

	fmt.Fprintf(w, "Component\\App\t")
	for _, app := range environments {
		fmt.Fprintf(w, "%s\t", app)
	}

	fmt.Fprintln(w)
	for _, env := range applications {
		fmt.Fprintf(w, "%s\t", env)
		for _, app := range environments {
			value := data[app][env]
			floatValue, _ := strconv.ParseFloat(value, 64)
			fmt.Fprintf(w, "%0.2f$\t", floatValue)
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	// Save the tabwriter output to a string
	output := sb.String()
	fmt.Println(output)
	if err != nil {
		log.Println(err)
	}
	return output
}

func SendClickUpMessage(workspaceID, channelID, token, message string) error {
	url := fmt.Sprintf("https://api.clickup.com/api/v3/workspaces/%s/chat/channels/%s/messages", workspaceID, channelID)

	payload := struct {
		ContentFormat string `json:"content_format"`
		Content       string `json:"content"`
	}{
		ContentFormat: "text/plain",
		Content:       message,
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("ClickUp API responded with status %d: %s", resp.StatusCode, string(body))
	}

	fmt.Println("✅ Message sent to ClickUp successfully")
	return nil
}

func main() {
	// lambda.Start(HandleRequest)
	slackURL, _ := os.LookupEnv("SLACKURL")
	slackChannel := flag.String("c", "", "The Slack Channel")
	awsAccount := flag.String("a", "", "The Aws Account Number")
	flag.Parse()

	// err := SendClickUpMessage(
	// 	os.Getenv("WORKSPACE_ID"),
	// 	os.Getenv("CHANNEL_ID"),
	// 	os.Getenv("CLICKUP_TOKEN"),
	// 	"✅ Dump from prod to uat is now done. This is an automated message.",
	// )

	// if err != nil {
	// 	fmt.Println("Error sending ClickUp message:", err)
	// }

	if *awsAccount == "" {
		fmt.Println("Error: -a flag is required, please provide a valid aws account")
		flag.PrintDefaults()
		os.Exit(1)
	}

	//if *awsProfile == "" {
	//		fmt.Println("Error: -p flag is required, please provide a valid aws profile")
	//	flag.PrintDefaults()
	//	os.Exit(1)
	//}

	if slackURL == "" {
		fmt.Println("You don't have a environment variable called SLACKURL so I will just print the output here.")
	}

	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		panic("configuration error, " + err.Error())
	}

	client = costexplorer.NewFromConfig(cfg)
	ACCOUNT_ID = *awsAccount

	HandleRequest(context.TODO(), slackURL, *slackChannel, flag.Args())
}
