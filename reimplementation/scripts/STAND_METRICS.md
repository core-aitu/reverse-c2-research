# Local stand metrics

From the reimplementation directory, run `python3 scripts/stand_metrics.py`. It prints one JSON sample; use `--project` for a different Compose project or `--role web` / `--role postgres` to select a component. `--seconds` sets the CPU sampling interval when an active container cgroup is readable.

The tool uses the local Docker socket only if the system Docker service is active. Run it with an account already authorized to read that socket. It does not start services. An unavailable reading is `null`. CPU is an average over the sample, with 100% meaning one logical core. Memory peak is for the lifetime of the current cgroup, not the sample interval. Restart count is Docker's counter for that container, not a count over the sampling interval. Exit and OOM describe the most recent terminal state only, not a history of events.

On an approved stand, run `python3 scripts/stand_metrics.py --samples 60 --every 60` for a bounded series of 60 samples, one JSON object per line. It ends automatically; there is no installed scheduler. The JSON has role labels and image build IDs, but no host, container name, PID, process arguments or request data.

Tests: `python3 -B scripts/test_stand_metrics.py`.
