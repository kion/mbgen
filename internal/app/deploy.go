package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type deployOptions struct {
	source      string
	destination string
	exclude     []string
	deleteOnly  bool
}

// buildDeployOptions returns the ordered rsync deploy stages: one stage per content dir
// (ordered so that content that is linked to uploads before the content that links to it,
// avoiding broken links mid-deploy), followed by a catch-all stage for everything else
// that excludes the dirs already handled by the dedicated stages.
// Deleting comes last, so that no page is online without the images and pages it refers to.
func buildDeployOptions(source string, destination string, destPathSeparator rune) []deployOptions {
	stageDirNames := []string{
		mediaDirName,
		deployPageDirName,
		deployPostDirName,
		deployPostsDirName,
		deployTagsDirName,
		deployCollectionsDirName,
		deployArchiveDirName,
	}
	deployOpts := make([]deployOptions, 0, len(stageDirNames)+2)
	for _, dirName := range stageDirNames {
		deployOpts = append(deployOpts, deployOptions{
			source:      fmt.Sprintf("%s%c%s%c", source, os.PathSeparator, dirName, os.PathSeparator),
			destination: fmt.Sprintf("%s%c%s", destination, destPathSeparator, dirName),
		})
	}
	source = fmt.Sprintf("%s%c", source, os.PathSeparator)
	return append(deployOpts,
		deployOptions{source: source, destination: destination, exclude: stageDirNames},
		deployOptions{source: source, destination: destination, deleteOnly: true},
	)
}

func uploadSite(config appConfig) {
	destination := config.deployPath
	if config.deployHost != "" {
		destination = config.deployHost + ":" + destination
		if config.deployUsername != "" {
			destination = config.deployUsername + "@" + destination
		}
	}
	rsyncDeploy(destination)
}

func rsyncDeploy(destination string) {
	if !dirExists(deployDirName) {
		sprintln("deploy dir does not exist - make sure to run the `mbgen generate` command first")
	} else {
		source, err := filepath.Abs(deployDirName)
		check(err)

		sprintln(
			" - deploy source: "+source,
			" - deploy destination: "+destination,
		)

		destPathSeparator := '/'
		for i := 0; i < len(destination); i++ {
			if destination[i] == '\\' {
				destPathSeparator = '\\'
				break
			}
		}

		deployOpts := buildDeployOptions(source, destination, destPathSeparator)

		for _, dOpts := range deployOpts {
			runDeployStage(dOpts)
		}
	}
}

func runDeployStage(dOpts deployOptions) {
	if dirExists(dOpts.source) {
		action := "deploy"
		if dOpts.deleteOnly {
			action = "delete what no longer exists"
		}
		fmt.Printf("\n - %s: %s -> %s\n", action, dOpts.source, dOpts.destination)
		args := []string{
			"--archive",
			"--compress",
			"--no-t",
			"--no-o",
			"--no-g",
			"--no-p",
			"--progress",
			"--verbose",
		}
		if dOpts.deleteOnly {
			// without the last two, all files would be compared a second time, as their times aren't synced
			args = append(args, "--delete", "--existing", "--ignore-existing")
		} else {
			// otherwise a dir that was replaced by a file makes rsync fail
			args = append(args, "--force")
		}
		for _, exclude := range dOpts.exclude {
			// the leading slash limits it to the top level
			args = append(args, "--exclude=/"+exclude)
		}
		args = append(args, dOpts.source)
		args = append(args, dOpts.destination)
		cmd := exec.Command("rsync", args...)
		output, err := cmd.Output()
		check(err)
		outputLines := strings.Split(string(output), "\n")
		for _, line := range outputLines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "sent") ||
				strings.HasPrefix(line, "total") {
				fmt.Println(" - " + line)
			}
		}
		fmt.Printf(" - %s: %s -> %s [complete]\n", action, dOpts.source, dOpts.destination)
	}
}
