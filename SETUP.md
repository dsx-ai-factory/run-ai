# Development Setup

Follow these steps to run the full Run:ai platform on your machine for development and testing. The first setup builds all the images and takes a while (about 30 minutes or more), so start it before you plan to work. For example, run it ahead of a workshop or hackathon.

## Prerequisites

- macOS or Linux (`amd64` or `arm64`).
- Recommended: 4 CPU cores, 16 GB RAM, and 100 GB free disk space.
- Docker installed and running (Podman also works; see the [local development guide](local-dev.md)).
- `make`, `git`, `curl`, `python3`, and `openssl` available on your `PATH`.

You don't need a physical GPU. The setup uses a simulated GPU operator.

## Setup

1. Clone the Run:ai repository:

   ```bash
   git clone --depth 1 https://github.com/dsx-ai-factory/run-ai.git
   cd run-ai
   ```

2. Start the full setup:

   ```bash
   ./local-dev.sh
   ```

   The script builds the images and deploys Run:ai to a local Kubernetes (Kind) cluster. It adds `runai.local` to `/etc/hosts` automatically and may ask for your `sudo` password to do so.

3. Wait for the setup to finish, then open <https://runai.local>. Sign in with the credentials shown at the end of the terminal output.

## Troubleshooting

- **Low on resources?** Run `./local-dev.sh --parallel 2 --skip-frontend` to reduce load.
- **Starting over?** Run `./local-dev.sh --teardown && ./local-dev.sh`.

For more information, see the [local development guide](local-dev.md).
