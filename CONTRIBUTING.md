# Contributing to CloudEvents sdk-go

:+1::tada: First off, thanks for taking the time to contribute! :tada::+1:

We welcome contributions from the community! Please take some time to become
acquainted with the process before submitting a pull request. There are just
a few things to keep in mind.

## Pull Requests

Typically a pull request should relate to an existing issue. If you have
found a bug, want to add an improvement, or suggest an API change, please
create an issue before proceeding with a pull request. For very minor changes
such as typos in the documentation this isn't really necessary.

For step by step help with managing your pull request, have a look at our
[PR Guidelines](pr_guidelines.md) document.

### Sign your work

Each PR must be signed. Be sure your `git` `user.name` and `user.email` are configured
then use the `--signoff` flag for your commits.

```console
git commit --signoff
```

### Check your change

Run these from the repository root:

| When | Command |
|---|---|
| Before every push | `make` |
| After changing a protocol (needs Docker) | `make integration` |
| When `make` reports a formatting problem | `make fmt` |
| When `make` reports an untidy `go.mod` or `go.sum` | `make tidy` |

`make` covers most of what CI checks. CI also runs the integration, conformance and observability
suites and a vulnerability scan on every pull request.

### Maintainers

If you are a maintainer of this repository, [here](maintainer_guidelines.md) is a brief
guide with helpful tips.
