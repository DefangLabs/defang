package stacks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/elicitations"
)

type manager struct {
	ec              elicitations.Controller
	recipes         RecipeLister
	targetDirectory string
	projectName     string
}

func NewManager(recipes RecipeLister, targetDirectory string, projectName string, ec elicitations.Controller) (*manager, error) {
	absTargetDirectory := ""
	if targetDirectory != "" {
		// abs path for targetDirectory
		var err error
		absTargetDirectory, err = filepath.Abs(targetDirectory)
		if err != nil {
			return nil, fmt.Errorf("failed to get absolute path for target directory: %w", err)
		}
	}
	return &manager{
		recipes:         recipes,
		targetDirectory: absTargetDirectory,
		projectName:     projectName,
		ec:              ec,
	}, nil
}

func (sm *manager) TargetDirectory() string {
	return sm.targetDirectory
}

func (sm *manager) List(ctx context.Context) ([]ListItem, error) {
	localStacks, err := sm.ListLocal()
	if err != nil {
		return nil, fmt.Errorf("failed to list local stacks: %w", err)
	}
	// sort stacks by name asc
	slices.SortFunc(localStacks, func(a, b ListItem) int {
		return strings.Compare(a.Name, b.Name)
	})
	return localStacks, nil
}

func (sm *manager) ListLocal() ([]ListItem, error) {
	return ListInDirectory(sm.targetDirectory)
}

type ErrOutside struct {
	Operation       string
	TargetDirectory string
}

func (e *ErrOutside) Error() string {
	cwd, _ := os.Getwd()
	return fmt.Sprintf("%s not allowed: target directory (%s) is different from working directory (%s)", e.Operation, e.TargetDirectory, cwd)
}

func (sm *manager) Load(ctx context.Context, name string) (*Parameters, error) {
	params, err := sm.LoadLocal(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w; %w", &ErrNotExist{ProjectName: sm.projectName, StackName: name}, err)
	}
	return params, err
}

func (sm *manager) LoadLocal(name string) (*Parameters, error) {
	params, err := ReadInDirectory(sm.targetDirectory, name)
	if err != nil {
		return nil, err
	}
	return params, nil
}

func (sm *manager) Create(params Parameters) (string, error) {
	if sm.targetDirectory == "" {
		return "", &ErrOutside{Operation: "Create", TargetDirectory: sm.targetDirectory}
	}
	return CreateInDirectory(sm.targetDirectory, params)
}

type GetStackOpts struct {
	Default     Parameters
	Interactive bool
	SelectStackOptions
}

func GetFallbackStack(defaults Parameters) (*Parameters, string, error) {
	if defaults.Provider != client.ProviderAuto && defaults.Provider != "" {
		whence := "DEFANG_PROVIDER"
		var fromEnv client.ProviderID
		if err := fromEnv.Set(os.Getenv("DEFANG_PROVIDER")); err == nil && fromEnv != defaults.Provider {
			whence = "--provider flag"
		}
		defaults.Name = DefaultBeta
		// When the provider is set via the -P flag, the region default in global.Stack
		// was computed before the flag was parsed (provider was still Auto), so it may be
		// empty. Resolve the provider's default region here so provider auth can proceed.
		if defaults.Region == "" {
			defaults.Region = client.GetRegion(defaults.Provider)
		}
		return &defaults, whence, nil
	}
	return nil, "", errors.New("no provider specified")
}

func (sm *manager) GetStack(ctx context.Context, opts GetStackOpts) (*Parameters, string, error) {
	// use --stack if available
	if opts.Default.Name != "" {
		return sm.getSpecifiedStack(ctx, opts.Default.Name) // TODO: merge with opts.Default?
	}
	// use legacy --provider if available
	if fallback, whence, err := GetFallbackStack(opts.Default); err == nil {
		return fallback, whence, nil
	}
	// fallback to interactive
	if opts.Interactive {
		return sm.getStackInteractively(ctx, opts) // TODO: merge with opts.Default?
	}
	// fallback to the "beta" stack
	fallback := opts.Default
	fallback.Name = DefaultBeta
	return &fallback, "fallback stack", nil
}

type ErrNotExist struct {
	ProjectName string
	StackName   string
}

func (e *ErrNotExist) Error() string {
	return fmt.Sprintf("stack %q does not exist for project %q", e.StackName, e.ProjectName)
}

func (sm *manager) getSpecifiedStack(ctx context.Context, name string) (*Parameters, string, error) {
	whence := "--stack flag"
	_, envSet := os.LookupEnv("DEFANG_STACK")
	if envSet {
		whence = "DEFANG_STACK environment variable"
	}
	stack, err := sm.LoadLocal(name)
	if err == nil {
		return stack, whence + " and local stack file", nil
	}
	if !os.IsNotExist(err) {
		return nil, "", err
	}
	return nil, "", &ErrNotExist{ProjectName: sm.projectName, StackName: name}
}

func (sm *manager) getStackInteractively(ctx context.Context, opts GetStackOpts) (*Parameters, string, error) {
	stackSelector := NewSelector(sm.ec, sm, sm.recipes)
	// TODO: pass fallback stack to selector wizard for pre-filling
	stack, err := stackSelector.SelectStack(ctx, opts.SelectStackOptions)
	if err != nil {
		return nil, "", fmt.Errorf("failed to select stack: %w", err)
	}
	return stack, "interactive selection", nil
}
