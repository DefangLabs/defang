package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/DefangLabs/defang/src/pkg"
	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/DefangLabs/defang/src/pkg/track"
)

var P = track.P

func promptForSample(ctx context.Context) (string, error) {
	sampleList, err := cli.FetchSamples(ctx)
	// Fetch the list of samples from the Defang repository
	if err != nil {
		return "", fmt.Errorf("unable to fetch samples: %w", err)
	}
	if len(sampleList) == 0 {
		return "", errors.New("no samples available")
	}

	sample := ""
	var sampleNames, sampleTitles, sampleIndex []string
	for _, s := range sampleList {
		sampleNames = append(sampleNames, s.Name)
		sampleTitles = append(sampleTitles, s.Title)
		sampleIndex = append(sampleIndex, strings.ToLower(s.Name+" "+s.Title+" "+
			strings.Join(s.Tags, " ")+" "+strings.Join(s.Languages, " ")))
	}

	err = survey.AskOne(&survey.Select{
		Message: "Choose a sample service:",
		Options: sampleNames,
		Help:    "The project code will be based on the sample you choose here.",
		Filter: func(filter string, value string, i int) bool {
			return strings.Contains(sampleIndex[i], strings.ToLower(filter))
		},
		Description: func(value string, i int) string {
			return sampleTitles[i]
		},
	}, &sample, survey.WithStdio(term.DefaultTerm.Stdio()))
	if err != nil {
		return "", fmt.Errorf("failed to select sample: %w", err)
	}

	return sample, nil
}

var defaultFolder = "project1"

const GenerateStartedEvt = "Generate Started"

type SetupResult struct {
	Folder string
}

func CloneSample(ctx context.Context, sample string) (SetupResult, error) {
	var err error
	if sample == "" {
		sample, err = promptForSample(ctx)
		if err != nil {
			return SetupResult{}, fmt.Errorf("failed to prompt for sample: %w", err)
		}
	}

	folder, err := promptForDirectory(sample)
	if err != nil {
		return SetupResult{}, err
	}
	track.Evt(GenerateStartedEvt, P("sample", sample), P("folder", folder))
	beforeGenerate(folder)
	term.Info("Fetching sample from the Defang repository...")
	err = cli.InitFromSamples(ctx, folder, []string{sample})
	if err != nil {
		return SetupResult{}, err
	}

	return SetupResult{Folder: folder}, nil
}

func promptForDirectory(defaultDirectory string) (string, error) {
	var folder string
	err := survey.AskOne(&survey.Input{
		Message: "What folder would you like to create the project in?",
		Default: defaultDirectory,
		Help:    "The generated code will be in the folder you choose here. If the folder does not exist, it will be created.",
	}, &folder, survey.WithStdio(term.DefaultTerm.Stdio()))
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(folder), nil
}

func beforeGenerate(directory string) {
	// Check if the current folder is empty
	if empty, err := pkg.IsDirEmpty(directory); !os.IsNotExist(err) && !empty {
		nonEmptyFolder := fmt.Sprintf("The folder %q is not empty. We recommend running this command in an empty folder.", directory)

		var confirm bool
		err := survey.AskOne(&survey.Confirm{
			Message: nonEmptyFolder + " Continue creating project?",
		}, &confirm, survey.WithStdio(term.DefaultTerm.Stdio()))
		if err == nil && !confirm {
			os.Exit(1)
		}
	}
}
