"""Write phase records and compare successful pairs from saved runs."""

import csv
import json
import random
import statistics

import traffic


def new_row(args, pair, workflow, name, iteration, scenario):
    row = dict(
        pair=pair,
        trial=name,
        workload=args.workload,
        iteration=iteration,
        driver=args.driver,
        sandbox=getattr(args, "sandbox", None),
        workflow=workflow,
        phase="edit" if iteration else "initial",
        scenario=scenario,
        status="ok",
        error="",
        **dict.fromkeys(traffic.FIELDS),
        driver_s=None,
    )
    row.update(
        dict.fromkeys(
            [
                "temp_c_before",
                "temp_c_after",
                "throttled_before",
                "throttled_after",
                "thermal_error",
                "diff_error",
                "network_error",
                "network_hosts",
                "blocked_hosts",
                "network_categories",
                "network_unparsed",
                "network_log_rotated",
                "acquire_s",
                "configure_s",
                "edit_s",
                "compose_s",
                "build_header_s",
                "pull_s",
                "transfer_s",
                "start_s",
                "clone_configure_s",
                "deploy_s",
                "verify_s",
                "build_ids",
                "build_work_s",
                "cached_steps",
                "total_steps",
                "history_error",
                "inference_startup_s",
                "startup_error",
            ]
        )
    )
    return row


def save(directory, row, events):
    with (directory / "events.jsonl").open("a") as f:
        print(json.dumps(dict(**row, steps=events)), file=f)
    with (directory / "results.csv").open("a") as f:
        writer = csv.DictWriter(f, fieldnames=row)
        if f.tell() == 0:
            writer.writeheader()
        writer.writerow(
            {
                k: json.dumps(v) if isinstance(v, (list, dict)) else v
                for k, v in row.items()
            }
        )
    print(
        row["pair"],
        row["workload"],
        row["workflow"],
        row["scenario"],
        row["iteration"],
        row["status"],
        round(row["wall_s"], 2),
        row["error"],
        flush=True,
    )


def median_interval(values):
    rng = random.Random(42)
    samples = sorted(
        statistics.median(rng.choices(values, k=len(values))) for _ in range(5000)
    )
    return samples[125], samples[4874]


def summary(directory):
    with (directory / "results.csv").open() as f:
        rows = list(csv.DictReader(f))
    path = directory / "experiment.json"
    plan = json.loads(path.read_text()) if path.exists() else {}
    workloads = plan.get("workloads") or dict.fromkeys(
        r.get("workload", "detection") for r in rows
    )
    for workload, config in workloads.items():
        print(workload)
        group = [r for r in rows if r.get("workload", "detection") == workload]
        summarize_workload(group, (config or {}).get("steps"), plan.get("repeat"))


def median_time(rows, key):
    values = [float(r[key]) for r in rows if r.get(key)]
    return f"{statistics.median(values):.2f}s" if values else "n/a"


def summarize_workload(rows, steps=None, planned=None):
    observed = {}
    for row in rows:
        index = int(row.get("iteration", 0 if row.get("phase") == "initial" else 1))
        row["iteration"] = index
        observed[index] = row.get("scenario") or row.get("phase")
    planned = planned or len({r["pair"] for r in rows})
    stages = dict(enumerate(steps)) if steps else observed
    for workflow in ("ssh", "topo"):
        group = [r for r in rows if r["workflow"] == workflow]
        completed = sum(
            r["status"] == "ok" and int(r["iteration"]) == max(stages) for r in group
        )
        print(f"{workflow} completed {completed}/{planned} trials")
    for index, label in sorted(stages.items()):
        paired = {}
        for workflow in ("ssh", "topo"):
            group = [
                r
                for r in rows
                if int(r["iteration"]) == index and r["workflow"] == workflow
            ]
            ok = [r for r in group if r["status"] == "ok"]
            lost = sum(float(r["wall_s"]) for r in group if r["status"] != "ok")
            paired[workflow] = {r["pair"]: float(r["wall_s"]) for r in ok}
            print(
                f"{index} {label} {workflow}: reached {len(group)}/{planned}, "
                f"{len(ok)} succeeded, {len(group) - len(ok)} failed ({lost:.2f}s), "
                f"medians wall {median_time(ok, 'wall_s')}, driver {median_time(ok, 'driver_s')}, verify {median_time(ok, 'verify_s')}"
            )
        savings = [
            t - paired["topo"][k]
            for k, t in paired["ssh"].items()
            if k in paired["topo"]
        ]
        if savings:
            print(
                f"Median SSH minus Topo: {statistics.median(savings):.2f}s ({len(savings)} pairs)"
            )

        if len(savings) >= 10:
            lower, upper = median_interval(savings)
            print(
                f"Approximate paired bootstrap 95% interval: [{lower:.2f}, {upper:.2f}] s"
            )
