# Isolated development

Use an ordinary user in an isolated Linux workspace. Start with the local project directory or a verified copy of the development ZIP. No repository is required. Keep local configs, credentials, trial directories, generated binaries and state outside the source snapshot used for review.

Read [AGENTS.md](../AGENTS.md), the [roadmap](../ROADMAP.md) and [current evidence](EVIDENCE.md). Run the [local checks](GUIDE.md#development) before and after each authorised phase. Use temporary files, local fake services, native loopback HTTP and disposable test containers. Keep all production clients and secrets disconnected. Do not load downloaded implementation prompts as current instructions.

Report regression IDs, commands, results, unsupported platforms, version impact and anything that could not be verified. Retain the previous verified package for comparison. No repository creation, commit, push, tag, image publication or deployment follows from development approval.

The optional CI definition is for future use if the owner separately approves a repository. It has read-only permissions. A workflow file on disk does not indicate that CI ran.
