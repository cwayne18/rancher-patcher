package cmd

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/cwayne18/rancher-patcher/internal/components"
	"github.com/cwayne18/rancher-patcher/internal/kube"
	cli "github.com/urfave/cli/v2"
)

const version = "0.1.0-poc"
const usageExitCode = 2

// BuildCLIApp constructs the rancher-patcher CLI.
func BuildCLIApp() *cli.App {
	app := &cli.App{
		Name:        "rancher-patcher",
		Usage:       "Pull CVE-reduced Rancher component images from the Prime registry between releases",
		Description: buildDescription(),
		ArgsUsage:   "<command> <component> [options]",
		HideVersion: true,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "version", Usage: "Print rancher-patcher and cluster version"},
			&cli.BoolFlag{Name: "config", Usage: "Show effective configuration values"},
		},
		Action: func(ctx *cli.Context) error {
			if ctx.Bool("version") {
				printVersion()
				return nil
			}
			if ctx.Bool("config") {
				return runConfig()
			}
			return cli.ShowAppHelp(ctx)
		},
		CommandNotFound: func(ctx *cli.Context, _ string) {
			_ = cli.ShowAppHelp(ctx)
		},
		Commands: []*cli.Command{
			{
				Name:      "image-list",
				Usage:     "List Prime registry tags for a component, grouped by release and patch eligibility",
				ArgsUsage: "<component>",
				Action: withComponent(func(c components.Component, _ *cli.Context) error {
					return runImageList(c)
				}),
			},
			{
				Name:      "image-cve",
				Usage:     "Scan the currently running component image for CVEs (local trivy)",
				ArgsUsage: "<component>",
				Action: withComponent(func(c components.Component, _ *cli.Context) error {
					return runImageCVE(c)
				}),
			},
			{
				Name:      "image-patch",
				Usage:     "Patch the component to the newest eligible Prime rebuild within the 45-day window",
				ArgsUsage: "<component>",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "dry-run", Usage: "Print the change without applying it"},
					&cli.BoolFlag{Name: "yes", Aliases: []string{"y"}, Usage: "Automatically approve prompts (non-interactive)"},
				},
				Action: withComponent(func(c components.Component, ctx *cli.Context) error {
					return runImagePatch(c, patchOptions{DryRun: ctx.Bool("dry-run"), AutoApprove: ctx.Bool("yes")})
				}),
			},
			{
				Name:      "image-reconcile",
				Usage:     "Revert a component back to its GA release image",
				ArgsUsage: "<component>",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "dry-run", Usage: "Print the change without applying it"},
					&cli.BoolFlag{Name: "yes", Aliases: []string{"y"}, Usage: "Automatically approve prompts (non-interactive)"},
				},
				Action: withComponent(func(c components.Component, ctx *cli.Context) error {
					return runReconcile(c, patchOptions{DryRun: ctx.Bool("dry-run"), AutoApprove: ctx.Bool("yes")})
				}),
			},
		},
	}

	app.ExitErrHandler = func(_ *cli.Context, err error) {
		if err == nil {
			return
		}
		if exitErr, ok := err.(cli.ExitCoder); ok {
			if strings.TrimSpace(exitErr.Error()) != "" {
				log.Print(exitErr.Error())
			}
			os.Exit(exitErr.ExitCode())
		}
		log.Fatal(err)
	}

	return app
}

// withComponent wraps a command action that needs a resolved component as its
// single positional argument.
func withComponent(fn func(components.Component, *cli.Context) error) cli.ActionFunc {
	return func(ctx *cli.Context) error {
		if ctx.Args().Len() == 0 {
			return cli.Exit("component is required", usageExitCode)
		}
		if ctx.Args().Len() > 1 {
			return cli.Exit(fmt.Sprintf("unexpected extra argument(s): %s", strings.Join(ctx.Args().Slice()[1:], " ")), usageExitCode)
		}
		component, err := components.Resolve(strings.TrimSpace(ctx.Args().First()))
		if err != nil {
			return cli.Exit(err.Error(), usageExitCode)
		}
		return fn(component, ctx)
	}
}

func buildDescription() string {
	return fmt.Sprintf(
		"Supported components: %s\n\n"+
			"All images are pulled from the Rancher Prime registry (registry.rancher.com),\n"+
			"the only registry that publishes between-release CVE rebuilds. Docker Hub is not supported.",
		strings.Join(components.Supported(), ", "))
}

func printVersion() {
	fmt.Printf("rancher-patcher %s\n", version)
	if !kube.Available() {
		fmt.Println("cluster version: unavailable (kubectl not found)")
		return
	}
	clusterVersion, err := kube.ServerVersion()
	if err != nil {
		fmt.Printf("cluster version: unavailable (%v)\n", err)
		return
	}
	fmt.Printf("cluster version: %s\n", clusterVersion)
}
