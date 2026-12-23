# Automatic SCIP indexers

GoreGraph detects installed indexers using build and package manifests at the
project root. An indexer needs to be installed separately, and the project's
dependencies and compiler tools need to be available.

| Indexer | Root markers | Installation |
| --- | --- | --- |
| Go | `go.mod` | `go install github.com/scip-code/scip-go/cmd/scip-go@latest` |
| TypeScript / JavaScript | `tsconfig.json`, `jsconfig.json`, `package.json` | `npm install -g @sourcegraph/scip-typescript` |
| Java / Kotlin | `pom.xml`, Gradle build or settings files | [SCIP Java installation](https://github.com/scip-code/scip-java/blob/main/docs/getting-started.md#install-scip-java) |
| C# / Visual Basic | A root-level `.sln`, `.slnx`, `.csproj` or `.vbproj` | `dotnet tool install --global scip-dotnet` |

Setup resolves an executable from absolute PATH entries outside the project and
outside the Git repository or GoreGraph workspace that contains it. A repository
that includes your home directory, such as one for dotfiles, does not count.
The discovered compiler-tool search directories are recorded during setup and
rechecked on each invocation, so background workers can find the same tools.
On Unix, root or the current user must own the executable, its directory and
every parent directory. The executable must lack group and other write
permissions. Directories must not be writable by everyone, except for parents
with the sticky bit such as `/tmp`. Tools installed by another account, for
example a Homebrew owned by a different user, are therefore skipped.
Group-writable directories, such as Homebrew's `bin`, are accepted, also as
parents. Members of
that group can replace programs there, so keep the group trusted. On macOS,
`staff` usually includes every local account. Setup lists skipped PATH
directories with the reason. Repeat `--enable-scip` after fixing them.
On macOS, volumes that ignore ownership, the default for many external drives,
are skipped because the owner cannot be verified there. Access control lists
are not evaluated on any platform.
On Windows, discovery currently supports native `.exe` launchers.
The npm Windows command shim is unsupported. Users of unsupported launchers can
generate a SCIP file with their indexer and use the explicit import command.

Automatic runs invoke the selected executable directly with fixed arguments,
use a separate private output path and time out after at most ten minutes.
On Linux and macOS, cancellation terminates the process group. On Windows,
cancellation terminates the indexer's process.

External tools can execute project build scripts and may download build
dependencies, generate files or modify ordinary build artifacts. Enable them for
trusted projects. GoreGraph does not install indexers or upload their results.
Java uses Maven's test-compile phase with tests skipped or Gradle's SCIP compile
tasks with rerun requested. Both invocations omit the default clean task.
An incremental Maven build can skip unchanged classes, producing a partial or
empty index. Older Java indexers may not have the current Gradle SCIP tasks.
Failed or empty index generation is reported and the existing static analysis
remains available. TypeScript indexing uses the root configuration or infers one
for JavaScript projects. Projects with separate configurations can be enabled
individually.

Upstream command references:

- [SCIP Go command-line source](https://github.com/scip-code/scip-go/blob/main/cmd/scip-go/main.go)
- [SCIP TypeScript usage](https://github.com/sourcegraph/scip-typescript)
- [SCIP Java command-line source](https://github.com/scip-code/scip-java/blob/main/scip-java/src/main/kotlin/org/scip_code/scip_java/commands/IndexCommand.kt)
- [SCIP .NET command-line source](https://github.com/sourcegraph/scip-dotnet/blob/main/ScipDotnet/Program.cs)
