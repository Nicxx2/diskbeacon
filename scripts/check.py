"""Run from the root with Python 3.10+. Requires Go, a C compiler and Playwright with Chromium."""
from pathlib import Path
import json
import re
import subprocess
import sys
import tempfile
import unittest

if not __debug__:
    raise RuntimeError("Run all checks with assertions enabled")

ROOT = Path(__file__).resolve().parents[1]
IGNORE = {".git", "node_modules", "vendor", ".venv", "dist", "__pycache__"}
REQUIRED = (
    "internal/beacon/notices.go", "internal/beacon/notices_test.go", "internal/beacon/fair_test.go",
    "internal/beacon/explorer.go", "internal/beacon/explorer_test.go",
    "docs/quickstart.md", "docs/screenshots/choose-drives.png",
    "compose.portainer.yaml", "docs/portainer.html", "internal/beacon/host_inventory.go",
    "compose.quickstart.yaml", "internal/beacon/pairing.go", "internal/beacon/pairing_test.go",
    "internal/beacon/host_reader.go", "internal/beacon/host_test.go", "internal/beacon/scope.go", "internal/beacon/scope_test.go",
    "scripts/baseline.py", "docs/BASELINE.md",
    "compose.hub.yaml", ".github/workflows/release.yml", "scripts/publish.py",
    "scripts/registry.py", "scripts/stage.py", "tests/test_publishing.py",
    "LICENSE", "CONTRIBUTING.md", "SECURITY.md", ".gitattributes", "scripts/source.py",
    "scripts/source-files.txt", "tests/test_source.py", "internal/beacon/endurance_test.go",
    ".github/ISSUE_TEMPLATE/bug_report.md", ".github/ISSUE_TEMPLATE/feature_request.md",
    "internal/beacon/longevity_test.go",
    "internal/beacon/protection.go", "internal/beacon/private_recovery.go", "internal/beacon/private_recovery_test.go",
    "internal/beacon/drive_edits.go", "internal/beacon/drives.go", "internal/beacon/drives_test.go",
    "internal/beacon/phase0_test.go", "internal/beacon/phase1_test.go",
    "internal/beacon/phase6_test.go",
    "internal/beacon/host_continuity.go", "internal/beacon/phase2_test.go",
    "internal/beacon/welcome_test.go", "internal/beacon/warnings.go", "internal/beacon/warnings_test.go",
    "internal/beacon/server_settings.go", "internal/beacon/server_settings_test.go",
    "internal/beacon/prerelease_test.go", "docs/PRE-RELEASE.md",
    "internal/beacon/input.go", "internal/beacon/security_test.go", "tests/accessibility.py",
    "docs/SECURITY-ACCESSIBILITY.md",
    "docs/QUALIFICATION.md", "scripts/artifacts.py", "scripts/upgrade.py", "scripts/guest.py", "tests/testdata/diskguest.go",
    "internal/beacon/qualification_test.go", "tests/test_artifacts.py", "THIRD_PARTY_NOTICES.txt",
    "scripts/soak.py", "scripts/idle.py", "internal/beacon/resilience_test.go",
    "scripts/transfers.py", "tests/transfer_fixture.py", "internal/beacon/transferlab_test.go",
    "internal/beacon/budgets.go", "internal/beacon/scheduling_test.go", "protection.split.example.json",
    "scripts/mounts.py", "internal/beacon/mountlab_test.go", "internal/beacon/recovery_test.go",
    "scripts/privacy.py", "tests/test_privacy.py", ".gitignore",
    "README.md", "AGENTS.md", "ROADMAP.md", "SPEC.md", "DESIGN.md",
    "docs/CLOUD.md", "docs/TESTING.md", "docs/RELEASES.md", "docs/SPACE-POLICY.md",
    "docs/GUIDE.md", "docs/EVIDENCE.md", "DOCKERHUB.md", "dockerhub-short.txt", "tests/test_docs.py",
    "compose.config.yaml", ".env.example", "internal/beacon/account.go", "docs/preview.html", "VERSION", "CHANGELOG.md",
    ".github/workflows/ci.yml", ".github/pull_request_template.md",
    "tests/fixtures/admission.json", "tests/test_release.py", "tests/test_fixtures.py",
    "scripts/release.py", "scripts/docs.py", "scripts/clients.py", "internal/beacon/clientlab_test.go", "docs/PROTECTION.md", "go.mod", "go.sum", "version.go", "cmd/diskbeacon/main.go",
    "internal/beacon/connection_store.go", "internal/beacon/web_connections.go", "internal/beacon/web_connections_test.go",
    "internal/beacon/web/app.js", "internal/beacon/web/index.html", "internal/beacon/web/style.css",
    "tests/browser.py", "tests/testdata/containerprobe.go", "scripts/container.py", "Dockerfile", "compose.yaml", "diskbeacon.example.json", "protection.example.json",
)


def run(*args, capture=False):
    print("+", *args, flush=True)
    return subprocess.run(args, cwd=ROOT, text=True, check=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def isolated(*args, capture=False):
    # A34 measures kernel TCP accepts for the whole network namespace.
    # Refuse to touch loopback until the child proves it left the runner.
    parent = Path("/proc/self/ns/net").readlink()
    setup = ('current=$(readlink /proc/self/ns/net); test -n "$current"; '
             'test "$current" != "$0"; ip link set lo up; exec "$@"')
    return run("unshare", "--user", "--map-root-user", "--net", "sh", "-ec",
               setup, str(parent), *args, capture=capture)


def check_files():
    for name in REQUIRED:
        path = ROOT / name
        if not path.is_file() or not path.stat().st_size:
            raise ValueError(f"missing or empty file {name}")
        if path.suffix == ".md":
            for link in re.findall(r"\[[^\]]+\]\(([^)]+)\)", path.read_text(encoding="utf-8")):
                if link.startswith(("https://", "http://", "#", "mailto:")):
                    continue
                target = (path.parent / link.split("#")[0]).resolve()
                if not target.is_relative_to(ROOT) or not target.exists():
                    raise ValueError(f"broken local link in {name}: {link}")


def check_go():
    sources = sorted(str(p.relative_to(ROOT)) for p in ROOT.rglob("*.go")
                     if not (set(p.relative_to(ROOT).parts) & IGNORE))
    module = (ROOT / "go.mod").is_file()
    if not module or not any(name.endswith("_test.go") for name in sources):
        raise ValueError("Go implementation requires root go.mod and Go tests")
    run("go", "version")
    for start in range(0, len(sources), 100):
        changes = run("gofmt", "-l", *sources[start:start+100], capture=True)
        if changes.strip():
            raise ValueError("format these Go files:\n" + changes)
    run("go", "mod", "verify")
    run("go", "mod", "tidy", "-diff")
    run("go", "vet", "./...")
    required = {
        "TestS67ReaderRecreation", "TestS68LimitedScope", "TestF15EmptyAndInaccessible", "TestN17SavedTopicEdit",
        "TestU46PrivatePairing", "TestU47PairBoundaries", "TestS69PairIsolation", "TestU49PairRecovery",
        "TestS70ReaderContinuity", "TestS71GenerationEvidence", "TestS72ReaderReturn",
        "TestS73ScanBoundaries", "TestS74LocalScanProof", "TestF16ScanGrant", "TestF17ScanInterrupted",
        "TestF18NestedSelection", "TestF19FileComparison", "TestF20FolderNavigation",
        "TestS76PairDirectory", "TestS77OriginReview",
        *("TestS76PairDirectory/"+case for case in ("extra-first", "extra-last", "marker-data", "marker-link",
                                                   "marker-dir", "marker-hardlink", "empty-marker")),
        "TestF21ScanProgress", "TestF22SelectionLimits", "TestS75ScanPreferences",
        "TestF24ScanChoiceWriteFailure", "TestF24ScanChoiceWriteFailure/select",
        "TestF24ScanChoiceWriteFailure/clear", "TestF25ScanBaselineWriteFailure",
        "TestF26ScanStateDetachment", "TestF26ScanStateDetachment/inspect",
        "TestF26ScanStateDetachment/folder-list", "TestF26ScanStateDetachment/share-list",
        "TestS78ShareReview", "TestS79ShareBoundaries",
        "TestN18PrivateEditor", "TestN19TopicRouting", "TestN20TopicEdits",
        "TestN21TopicPersistence", "TestN22TopicLimits", "TestN23IndependentRetries",
        "TestN24ConcurrentTopicChecks", "TestN25TopicDiscovery", "TestN26TopicCancellation",
        *(f"TestS70ReaderContinuity/{case}" for case in ("reader", "both", "web", "instance", "boot", "clone",
                                                       "mount", "missing", "replacement", "atomic", "late",
                                                       "generation", "generation-paused", "generation-save",
                                                       "counter-lost", "unchanged")),
        *(f"TestU47PairBoundaries/{case}" for case in ("expiry", "backwards", "attempts", "write", "changed", "remove", "detached")),
        *(f"TestS67ReaderRecreation/{case}" for case in ("reader", "both", "limited", "replacement")),
        *(f"TestS68LimitedScope/{case}" for case in ("clean", "unrelated", "inside", "missing")),
        "TestF08ClockCorrection", "TestF08ComparisonOrder", "TestF09CriticalScanAdmission", "TestA28ExclusionLimit",
        "TestA28UnavailableQueue", "TestA29ManualOverflow", "TestA29RetainInactive", "TestA29CleanupEvidence",
        "TestN13WebReceipt", "TestN14WebFilters", "TestS54WebDestinations", "TestS55WebSecrets",
        "TestC11ClientEdit", "TestC12ClientIdentity", "TestC12ClientIdentity/qb", "TestC12ClientIdentity/sab",
        "TestC13ClientProtection", "TestC13ClientProtection/busy", "TestC13ClientProtection/mode", "TestC13ClientProtection/held",
        "TestC13ClientProtection/waiting", "TestC13ClientProtection/Pending", "TestC13ClientProtection/Uncertain",
        "TestC14ClientIsolation", "TestC15ClientReview", "TestC16ClientWatchRemoved",
        "TestC08WebBusy", "TestC09WebConcurrent", "TestC10WebMappingChange", "TestN15WebManaged",
        "TestA42WebClients", "TestA43WebControlBoundary",
        "TestN08PublishApproval", "TestA39RejectedConnection", "TestQ07UnknownOrder",
        "TestA39RejectedConnection/qb", "TestA39RejectedConnection/sab",
        "TestS16ObservationRestart", "TestS16ObservationRestart/native", "TestS16ObservationRestart/pinned",
        "TestS17LegacyEvidence",
        "TestS18DiscoveryScope", "TestS19DiscoveryBoundaries", "TestS20DiscoveryCache", "TestS21DiscoveryAccess",
        "TestS23DiscoveryReconcile", "TestS24DiscoveryTableLimits", "TestS25DiscoveryPublication", "TestA41DiscoveryIsolation", "FuzzDiscovery",
        "TestS26DriveSelection", "TestS27DriveRequests", "TestS28DriveMismatch", "TestS29DriveCancellation",
        "TestS30DrivePersistence", "TestS31DriveRaces", "TestS33DriveBoundaries", "TestS34DriveReview",
        "TestPrivateConsoleBound", "TestMultiDriveRules", "TestConcurrentGroupEdits", "TestU30DriveWarnings", "TestU31WarningBoundaries", "TestU32WarningRace", "TestN10WarningRetries",
        "TestU33WarningNoOpAndExpiry", "TestN11ReturnWhileQuiet", "TestN12RetryAfterMute",
        "TestS40HostInventory", "TestS41HostReplacement", "TestS42HostReply", "TestS43HostSelection",
        "TestS56DriveGap", "TestS57DriveRenumber", "TestS58DriveMove", "TestS59DriveReplacement",
        "TestS60DriveCollision", "TestS61DriveAtomic", "TestS62DriveEvidence",
        "TestS63DriveDelayed", "TestS64DriveRestart", "TestS65StorageInbox", "TestS66StorageLimits",
        "TestA45BothBottlenecks", "TestN16NewStorage", "TestF13Explorer", "TestF14ExplorerBoundary",
        "TestS44HostSlow", "TestS45HostSocket",
        "TestS47PrivateRefresh", "TestS48RefreshBudget", "TestS49FolderPermission", "TestS50DockerNamespaces", "TestS51PrivateCgroup", "TestF10FolderBoundary", "TestF11FolderChoice", "TestF12FolderScope", "TestS52NAS", "TestS53SystemShares", "TestU34HostSetup",
        "TestS38PreferenceRestart", "TestS39WarningShrink",
        "TestS35QuietMonitoring", "TestS36WarningSelection", "TestS37AtomicWarningEdit",
        "TestU20ServerSettings", "TestU21ServerSettingsBoundaries", "TestU22ServerSettingsFailures",
        "TestU22ServerSettingsFailures/detached", "TestU22ServerSettingsFailures/write-failed",
        "TestU22ServerSettingsFailures/malformed", "TestU22ServerSettingsFailures/unknown-version",
        "TestU24WelcomeLifecycle", "TestU25WelcomeSkip", "TestU26WelcomeRollback", "TestU26WelcomeRollback/orphan",
        "TestU25WelcomeSkip/skip", "TestU25WelcomeSkip/same", "TestU25WelcomeSkip/custom",
        "TestU25WelcomeSkip/existing", "TestU27WelcomeRequests",
        "TestU23ServerSettingsConcurrent", "TestN09ServerName", "TestA40ServerNameIsolation",
        "TestN05RecurringIncident", "TestN06BacklogAndApproval", "TestN07ExtendedOutage",
        "TestA30SharedApproval", "TestA31ConcurrentTabs", "TestA32LostCommandReply",
        "TestA33RecoveryOptIn", "TestA34PrivateCycle", "TestA35AccessEvidence", "TestA36RecoveryBudget",
        "TestR10RepeatedArrivals", "TestA38IncompleteQueue",
        "TestA36RecoveryBudget/incomplete-qb", "TestA36RecoveryBudget/incomplete-sab",
        *(f"TestA38IncompleteQueue/{kind}/{placement}" for kind in ("qb", "sab")
          for placement in ("same", "shared", "independent")),
        "TestA07SABBoundaries/missing-dir", "TestA07SABBoundaries/null-dir", "TestA07SABBoundaries/duplicate-root",
        "TestA07SABBoundaries/partial-identity", "TestA20SplitTorrent/missing-name", "TestA20SplitTorrent/understated",
        "TestD14NullConfiguration", "TestD15ResetRejectsSetupCode", "TestD15LegacyRecovery",
        "TestU05RequestBoundary", "TestU06StrictInput", "TestC05CredentialFiles",
        "TestC06RetestRevokesApproval", "TestC07CredentialSeparation",
        "TestD07LostDatabase", "TestD08DetachedState", "TestD09LiveTruncate", "TestD10DurableCommit", "TestD12DetachedCommand", "TestD13DamagedPage",
        "TestS13LateReader", "TestS14MissedRecovery", "TestS15ConcurrentDashboard", "TestA26InFlightPreflight", "TestA27EmptyPlan",
        "TestF05InterruptedScan", "TestF06ScanBaseline", "TestF07RootReplacement",
        "TestR05Retention", "TestR07QueueChurn",
        "TestR11HistoryRollback", "TestR12HistoryDays", "TestR13HistoryPersistence",
        "TestR14HistoryTransaction", "TestR15HistoryPrivacy",
        "TestA15ProjectionKeepsEveryDrive",
        "TestA16SplitConfig",
        "TestA17SplitReservations",
        "TestA18ProcessingLimits",
        "TestA19FairAdmissions",
        "TestA20SplitTorrent",
        "TestA21EveryMountRequired",
        "TestA22ChangedRouteRestartsDwell", "TestA24ProcessingRecovery", "TestA25DelayedInitialCheck",
        "TestN04DriveReturnsFull", "TestA09ClientDisarmDropsHold", "TestA09MissingJobDropsHold",
        "TestA10MissingCredentialOnStartup", "TestA10SeparatePools", "TestA11WaitingRecovery",
        "TestA11QueueStorageFailure", "TestA11MalformedReceipt", "TestA12CrashAtDispatch",
        "TestS11MarkedRestart", "TestS11MountRecreation", "TestA13DetachBetweenPollAndCommand",
        "TestD06SQLiteFull", "TestA14UnknownDestination",
        "TestA05HTTPControl", "TestA01ManualOverride", "TestA05Mapping",
        "TestA08DryRunStillSpendsBytes", "TestA01A03A05Shared", "TestA04StableAdmissions", "TestQ02ProtectionSizes", "FuzzDescriptors",
        "TestA02AmbiguousRestart", "TestA01A05Reconcile", "TestA07SABBoundaries", "TestA02IntentOnly",
        "TestS01Config", "TestS02Capacity", "TestS03Boundaries", "TestS04Blocked",
        "TestU03ClaimUpgradeRestart", "TestU03InvalidAndFailedSetup", "TestU03SetupLimit", "TestU03CodeDuringInitialWrite", "TestU04OfflineRecovery",
        "TestS05U02HTTP", "TestS06Identity", "TestS07Dwell", "TestS08D02Restart",
        "TestD02RejectNewOrFailedMigration", "TestS09ReadOnly", "TestR01Unchanged",
        "TestC01C02C03N01N03", "TestC01RejectRedirectAndHTML", "TestReadOnly",
        "TestR02LargeDirectory", "TestF01F02F03", "TestF04Comparable", "TestQ01Q02ReadOnly", "FuzzBudget",
        "TestQ03Q04Q05Q06AllExamples", "TestActiveWritersFirst",
        "TestLocalHostAndSessionExpiry", "TestN02NoRepeatedAlerts", "TestStateCannotFollowMonitoredSymlink", "TestN02RetryOnlyWhileCurrent",
    }
    required.update("TestA34PrivateCycle/" + case for case in (
        "unchanged", "dashboard", "untracked", "second", "external-at-preflight",
        "keep", "keep-write-failure", "gap", "clock", "restart", "lost", "revoked", "mode", "force",
    ))
    required.update("TestMultiDriveRules/" + case for case in (
        "save", "switch", "timing", "stale", "duplicate", "missing", "small", "rollback", "cancel",
    ))
    check_go_suites(required)
    check_allocations()
    with tempfile.TemporaryDirectory() as output:
        exe = str(Path(output) / "diskbeacon")
        run("go", "build", "-buildvcs=false", "-trimpath", "-o", exe, "./cmd/diskbeacon")
        if run(exe, "-version", capture=True).strip() != (ROOT / "VERSION").read_text().strip():
            raise ValueError("binary version drift")
        result = run(sys.executable, "-B", "scripts/baseline.py", "--current", exe, capture=True)
        print(result, end="")
        if result.splitlines().count("D28 single-volume and JSON restart, saved rules, scan, history and incident passed") != 1:
            raise ValueError("Missing populated installation evidence")
        if result.splitlines().count("D29 saved server name, restart, reset and independent drive history passed") != 1:
            raise ValueError("Missing server settings upgrade evidence")
        if result.splitlines().count("D31 first-run and returning account checks passed") != 1:
            raise ValueError("Missing first-run evidence")
        if result.splitlines().count("D32 discovery opt-in and removal preserved both populated installations") != 1:
            raise ValueError("Missing discovery upgrade evidence")
        if result.splitlines().count("D33 drive choices stayed empty on both upgrades") != 1:
            raise ValueError("Missing drive selection upgrade evidence")
        if result.splitlines().count("D34 warning choices preserved both upgrades") != 1:
            raise ValueError("Missing warning preference upgrade evidence")


def check_go_suites(required):
    # Each run must independently prove that the required cases passed.
    for mode in ("-cover", "-race"):
        log = isolated("go", "test", "-json", "-count=1", mode, "./...", capture=True)
        passed = set()
        empty = set()
        for line in log.splitlines():
            record = json.loads(line)
            # Without coverage Go reports a package-level skip for these two
            # testless packages. Require the go tool's own matching diagnostic.
            package = record.get("Package")
            if (mode == "-race" and package in ("diskbeacon", "diskbeacon/cmd/diskbeacon")
                    and record["Action"] == "output" and "Test" not in record
                    and " ".join(record["Output"].split()) == f"? {package} [no test files]"):
                empty.add(package)
            if record["Action"] == "skip":
                if "Test" not in record and package in empty:
                    empty.remove(package)
                    continue
                raise ValueError(f"{mode} skipped test or package: {record}")
            if record["Action"] == "pass" and record.get("Test"):
                passed.add(record["Test"])
            if "coverage:" in record.get("Output", ""):
                print(record["Output"].strip())
        if required - passed:
            raise ValueError(f"{mode} missing passing scenarios: {sorted(required - passed)}")
        print(f"{mode} verified {len(required)} required Go results")


def check_allocations():
    # Bound allocated bytes per plan on a fixed queue. Elapsed time is
    # diagnostic only because CI and dedicated machines have different CPUs.
    log = run("go", "test", "-run=^$", "-bench=^BenchmarkBusyPlan$", "-benchmem",
              "-benchtime=10x", "-count=1", "./internal/beacon", capture=True)
    print(log, end="")
    results = re.findall(r"^BenchmarkBusyPlan(?:-\d+)?\s+10\s+.*?\s(\d+) B/op", log, re.M)
    if len(results) != 1 or int(results[0]) > 6 << 20:
        raise ValueError("Missing or excessive 2,032-job planner allocation result (6 MiB limit)")


def check_python():
    sys.path.insert(0, str(ROOT))
    tests = unittest.defaultTestLoader.discover(str(ROOT / "tests"))
    required = {
        "test_sound_project_guide", "test_tasker_project", "test_tasker_routing", "test_limit_counts_utf8_bytes", "test_drift_or_ambiguous_yaml",
        "test_installation_copy_by_version", "test_chart_capture_refresh", "test_candidate_installation_drift",
        "test_release_discovery", "test_stable_discovery_copy", "test_portainer_profile", "test_portainer_quickstart", "test_one_paste", "test_quickstart_drift", "test_discovery_guide", "test_build_and_setup", "test_public_quick_start", "test_legacy_quick_start", "test_optimized_checks_refused", "test_reset_instructions",
        "test_unique_examples", "test_example_arithmetic", "test_private_paths_and_literals",
        "test_examples_and_attribution", "test_diagnostics_never_echo_content_or_filenames",
        "test_exact_notice_contacts", "test_docker_tokens", "test_private_blob_rejection",
        "test_private_source_never_archived", "test_isolated_test_network", "test_required_isolated_results",
        "test_empty_go_packages", "test_required_browser_results",
        "test_image_metadata_and_unknown_binary", "test_working_copy_does_not_follow_links",
        "test_index_and_commit_use_object_contents", "test_development", "test_stable_and_candidate",
        "test_precedence_is_numeric", "test_invalid_versions", "test_bad_tags_and_rollback",
        "test_changelog_mismatch_empty_duplicate_or_wrong_order", "test_future_development_after_release",
        "test_extra_version_lines_rejected", "test_patch_minor_major_boundaries",
        "test_previous_matches_changelog", "test_release_chronology", "test_docker_version_length",
        "test_blob_integrity", "test_platform_label_and_runtime", "test_notice_text",
        "test_stale_executable", "test_suggestion_length",
        "test_exact_source", "test_unreviewed_or_unsafe_source", "test_verification_workflow",
        "test_ci_events", "test_ci_gates",
        "test_project_licence", "test_nested_private_files", "test_compressed_layers",
        "test_release_sequence", "test_lost_reply_and_partial", "test_forbidden_promotion",
        "test_concurrent_publication", "test_artifact_tampering", "test_stable_upgrade",
        "test_release_context", "test_release_workflow", "test_isolated_public_pulls", "test_registry_protocol",
        "test_publisher_diagnostics", "test_publisher_write_errors", "test_organization_login",
        "test_registry_history", "test_release_installation", "test_standalone_release_links", "test_wire_rehearsal",
        "test_prior_pointer_changed", "test_incomplete_release_history",
        "test_ambiguous_registry_evidence", "test_conflicting_empty_repository", "test_hidden_release_headings",
        "test_staged_bytes", "test_release_bundle_isolation", "test_conflicting_latest_listing", "test_reject_broken_approval",
    }

    class Result(unittest.TextTestResult):
        def addSuccess(self, test):
            super().addSuccess(test)
            required.discard(test.id().split(".")[-1])

    result = unittest.TextTestRunner(verbosity=2, resultclass=Result).run(tests)
    if not result.wasSuccessful() or result.skipped or result.expectedFailures or required:
        raise ValueError(f"Python failures, skips or missing passing scenarios: {sorted(required)}")


def check_browser_results(browser):
    for result in ("U18 drive identities, partial scans and critical guidance passed",
                   "U19 explicit ntfy send and failed resend passed",
                   "U20 server settings, conflicting edits and logout passed",
                   "U24 first-run guidance, interruption and private skip passed",
                   "U28 scoped discovery, refresh and stale inventory passed",
                   "U29 drive selection, stale edits and local monitoring passed",
                   "U30 warning preference, stale draft and interrupted reply passed",
                   "U35 offline Portainer setup, host choices and access guidance passed",
                   "U36 private refresh and explicit folder choices passed",
                   "U37 NAS stack and scoped folder selection passed",
                   "U38 website alerts and both download clients passed",
                   "U39 confirmed drive move and stale selection passed",
                   "U40 history range, cursor and isolation passed",
                   "U41 comparison anchors and extrema passed",
                   "U42 bounded snapshot explorer passed",
                   "U43 persistent arrival and deferral passed",
                   "U44 system share availability during recovery passed",
                   "U45 saved topic edit and cancellation passed",
                   "U48 private setup file and renewal passed",
                   "U50 reader retry and focused drive review passed",
                   "U51 explicit scan access and scope guidance passed",
                   "U52 nested choices, saved scans and progress passed",
                   "U53 private topic controls and drive routing passed",
                   "U54 saved client credentials and identity changes passed",
                   "U55 private setup and guided drive choices passed",
                   "U56 scan pressure, muted limits and recovery passed",
                   "U57 scoped allocation and incomplete reports passed",
                   "U58 private read-only share instructions passed",
                   "U59 ready, running and stopped scans passed",
                   "U60 effective topic routes and rule links passed",
                   "U61 rule preview, history and returning owners passed",
                   "U62 scoped menus, keyboard and touch passed",
                   "U63 history gaps and single reading continuity passed",
                   "U64 per-drive activity disclosure and privacy passed",
                   "U65 scan scope, partial totals and omitted detail passed",
                   "U66 prior report, changing scope and safe cancellation passed",
                   "U67 verified shares, local edits and removals passed",
                   "U68 standard stack, custom fallback and stale share drafts passed",
                   "U69 explicit monitoring, eligible selections and stale consent passed",
                   "U70 separated stop, original drive and reader recovery passed",
                   "U71 rule bounds, collapsed timing and unconfirmed save passed",
                   "U72 quiet safeguards, capacity refresh and stale drafts passed",
                   "U73 private replacements, route status and topic boundaries passed",
                   "U74 explicit sends, stale tests and lost save replies passed",
                   "U75 priority jobs, explicit modes and incomplete readings passed",
                   "U76 uncertain command review, reply loss and emergency stop passed",
                   "U77 uncertain account creation and returning sign-in passed",
                   "U78 stale setup choices and session loss passed"):
        if browser.splitlines().count(result) != 1:
            raise ValueError(f"Missing browser regression evidence for {result}")


def main():
    run(sys.executable, "-B", "scripts/privacy.py")
    run(sys.executable, "-B", "scripts/source.py")
    check_files()
    run(sys.executable, "-B", "scripts/release.py")
    run(sys.executable, "-B", "scripts/docs.py")
    check_python()
    run("go", "vet", "tests/testdata/diskguest.go")
    run("go", "vet", "tests/testdata/containerprobe.go")
    check_go()
    browser = run(sys.executable, "-B", "tests/browser.py", capture=True)
    print(browser, end="")
    check_browser_results(browser)
    audit = run(sys.executable, "-B", "tests/accessibility.py", capture=True)
    print(audit, end="")
    for theme in ("light", "dark"):
        for width in (320, 1280):
            if audit.count(f"{theme} {width} 120 views ") != 1:
                raise ValueError(f"Missing accessibility run for {theme} at {width}px")
    if "Accessibility and session checks passed" not in audit:
        raise ValueError("Missing accessibility result")
    print("Applicable local checks passed. Consult docs/TESTING.md for additional gates.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        if getattr(error, "stdout", None):
            print(error.stdout, file=sys.stderr)
        print(f"Check failed: {error}", file=sys.stderr)
        sys.exit(1)
