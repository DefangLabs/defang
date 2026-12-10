package stacks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/joho/godotenv"
)

type Parameters struct {
	Name      string
	Provider  client.ProviderID
	Recipe    modes.Recipe
	Region    string
	Variables map[string]string
}

func NewParametersFromContent(name string, content []byte) (*Parameters, error) {
	variables, err := parseContent(string(content))
	if err != nil {
		return nil, err
	}
	params, err := paramsFromMap(variables)
	if err != nil {
		return nil, fmt.Errorf("could not parse stack %q: %w", name, err)
	}
	params.Name = name
	return params, nil
}

func (sp Parameters) ToMap() map[string]string {
	// make a copy to avoid modifying the original
	vars := make(map[string]string, len(sp.Variables))
	for k, v := range sp.Variables {
		vars[k] = v
	}
	if sp.Provider != "" {
		vars["DEFANG_PROVIDER"] = sp.Provider.String()
		regionVarName := client.GetRegionVarName(sp.Provider)
		if regionVarName != "" && sp.Region != "" {
			vars[regionVarName] = sp.Region
		}
	}
	if sp.Recipe != modes.RecipeUnspecified {
		vars["DEFANG_RECIPE"] = strings.ToLower(sp.Recipe.String())
	}
	return vars
}

func paramsFromMap(variables map[string]string) (*Parameters, error) {
	if variables == nil {
		return nil, errors.New("properties map cannot be nil")
	}
	var region string
	var provider client.ProviderID
	if val, ok := variables["DEFANG_PROVIDER"]; ok {
		err := provider.Set(val)
		if err != nil {
			return nil, fmt.Errorf("invalid DEFANG_PROVIDER value: %w", err)
		}
		regionVarName := client.GetRegionVarName(provider) // FIXME: GCP supports 5 different region vars
		region = variables[regionVarName]
	}
	var recipe modes.Recipe
	if val, ok := variables["DEFANG_RECIPE"]; ok {
		recipe = modes.ParseRecipe(val)
	} else if val, ok := variables["DEFANG_MODE"]; ok {
		recipe = modes.ParseRecipe(val)
	}
	return &Parameters{
		Variables: variables,
		Provider:  provider,
		Region:    region,
		Recipe:    recipe,
	}, nil
}

var stackNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

const (
	DefaultBeta = "beta"
	Directory   = ".defang"
)

func MakeDefaultName(providerId client.ProviderID, region string) string {
	compressedRegion := strings.ReplaceAll(region, "-", "")
	return strings.ToLower(providerId.String() + compressedRegion)
}

func CreateInDirectory(workingDirectory string, params Parameters) (string, error) {
	if params.Name == "" {
		return "", errors.New("stack name cannot be empty")
	}
	if err := ValidateStackName(params.Name); err != nil {
		return "", err
	}

	content, err := Marshal(&params)
	if err != nil {
		return "", err
	}

	defangDir := filepath.Join(workingDirectory, Directory)
	if err := os.MkdirAll(defangDir, 0700); err != nil {
		return "", err
	}
	filename := filename(workingDirectory, params.Name)
	f, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			instructions := fmt.Sprintf(
				"If you want to overwrite it, please spin down the stack and remove stack file first.\n"+
					"    defang down --stack %s && rm .defang/%s",
				params.Name,
				params.Name,
			)
			return "", fmt.Errorf(
				"stack file already exists for %q.\n%s",
				params.Name,
				instructions,
			)
		}
		return "", err
	}
	defer f.Close()

	_, err = f.WriteString(content)
	if err != nil {
		os.Remove(filename)
		return "", err
	}

	return filename, nil
}

func (p *Parameters) Account() string {
	switch p.Provider {
	case client.ProviderAWS:
		return p.Variables["AWS_PROFILE"]
	case client.ProviderGCP:
		return p.Variables["GCP_PROJECT_ID"]
	case client.ProviderAzure:
		return p.Variables["AZURE_SUBSCRIPTION_ID"]
	default:
		return ""
	}
}

// for shell printing for converting to string format of StackParameters
type ListItem struct {
	Name       string
	Provider   client.ProviderID
	Mode       modes.Recipe
	Region     string
	Account    string
	Default    bool
	DeployedAt time.Time
}

func List() ([]ListItem, error) {
	return ListInDirectory(".")
}

func ListInDirectory(workingDirectory string) ([]ListItem, error) {
	defangDir := filepath.Join(workingDirectory, Directory)
	files, err := os.ReadDir(defangDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var stacks []ListItem
	for _, file := range files {
		if file.IsDir() {
			continue // not a stack file, e.g. .defang/recipes
		}
		filename := filename(workingDirectory, file.Name())
		content, err := os.ReadFile(filename)
		if err != nil {
			term.Warnf("Skipping unreadable stack file %s: %v\n", filename, err)
			continue
		}

		params, err := NewParametersFromContent(file.Name(), content)
		if err != nil {
			term.Warnf("Skipping invalid stack file %s: %v\n", filename, err)
			continue
		}
		stacks = append(stacks, ListItem{
			Name:     params.Name,
			Provider: params.Provider,
			Mode:     params.Recipe,
			Region:   params.Region,
			Account:  params.Account(),
		})
	}

	return stacks, nil
}

func parseContent(content string) (map[string]string, error) {
	return godotenv.Parse(strings.NewReader(content))
}

func Marshal(params *Parameters) (string, error) {
	if params == nil {
		return "", nil
	}
	return godotenv.Marshal(params.ToMap()) // TODO: should append LF at EOF
}

func RemoveInDirectory(workingDirectory, name string) error {
	if name == "" {
		return errors.New("stack name cannot be empty")
	}
	if err := ValidateStackName(name); err != nil {
		return err
	}
	path := filename(workingDirectory, name)
	// delete the stack file
	return os.Remove(path)
}

func ReadInDirectory(workingDirectory, name string) (*Parameters, error) {
	path := filename(workingDirectory, name)
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return NewParametersFromContent(name, content)
}

// This was basically ripped out of godotenv.Overload/Load. Unfortunately, they don't export
// a function that loads a map[string]string, so we have to reimplement it here.
func LoadStackEnv(params Parameters, overload bool) error {
	currentEnv := map[string]string{}
	rawEnv := os.Environ()
	for _, rawEnvLine := range rawEnv {
		key, value, found := strings.Cut(rawEnvLine, "=")
		if found {
			currentEnv[key] = value
		}
	}

	paramsMap := params.ToMap()
	for key, value := range paramsMap {
		if envValue, ok := currentEnv[key]; ok && envValue != value && !overload {
			term.Warnf("The variable %q is set in both the stack and the environment. The value from the environment will be used.\n", key)
		}
		if _, ok := currentEnv[key]; !ok || overload {
			err := os.Setenv(key, value)
			if err != nil {
				return fmt.Errorf("could not set env var %q: %w", key, err)
			}
		}
	}

	return nil
}

func filename(workingDirectory, stackname string) string {
	return filepath.Join(workingDirectory, Directory, stackname)
}

func PrintCreateMessage(stackName string) {
	term.Infof("A stack file has been created at `.defang/%s`.", stackName)
	term.Printf(
		"This file contains the configuration for this stack.\n"+
			"We recommend you commit this file to source control, so it can be used by everyone on your team.\n"+
			"You can now deploy using `defang up --stack=%s`.\n"+
			"To learn more about stacks, visit https://s.defang.io/stacks\n",
		stackName,
	)
}

func ValidateStackName(val string) error {
	if len(val) > 16 {
		term.Warnf("stack name %q is longer than 16 characters, you may run into issues with resource name length", val)
	}
	if !stackNamePattern.MatchString(val) {
		return errors.New("Value must be alphanumeric and start with a letter")
	}
	return nil
}
