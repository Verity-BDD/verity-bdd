import re
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[4]
WORKFLOW = ROOT / ".github" / "workflows" / "mutation.yml"
CI = ROOT / ".github" / "workflows" / "ci.yml"
DOC = ROOT / "docs" / "mutation-testing.md"
DOC_INDEX = ROOT / "docs" / "index.md"
GOMUTANTS_COMMIT = "1f168cd748ccd813f1b5c6a508f54c5a8724cdbe"
CONTRACT_COMMAND = (
    "python3 -m unittest discover -s .github/scripts/mutation/tests "
    "-p 'test_*.py' -v"
)


def action_refs(text: str) -> list[str]:
    return re.findall(r"(?m)^\s+-?\s*uses:\s*([^\s#]+)", text)


class MutationWorkflowContractTest(unittest.TestCase):
    def workflow(self) -> str:
        self.assertTrue(WORKFLOW.is_file(), f"missing mutation workflow: {WORKFLOW}")
        return WORKFLOW.read_text()

    def test_pull_request_job_uses_a_separate_pinned_toolchain(self) -> None:
        workflow = self.workflow()
        self.assertIn("  pull_request:", workflow)
        self.assertNotIn("  push:", workflow)
        self.assertIn("permissions:\n  contents: read", workflow)
        self.assertIn("go-version: '1.26.10'", workflow)
        self.assertNotIn("matrix:", workflow)

        refs = action_refs(workflow)
        self.assertEqual(len(refs), 3, refs)
        self.assertTrue(any(ref.startswith("actions/checkout@") for ref in refs), refs)
        self.assertTrue(any(ref.startswith("actions/setup-go@") for ref in refs), refs)
        self.assertTrue(any(ref.startswith("actions/upload-artifact@") for ref in refs), refs)
        self.assertTrue(
            all(re.fullmatch(r"[^@\s]+@[0-9a-f]{40}", ref) for ref in refs),
            refs,
        )
        self.assertIn("persist-credentials: false", workflow)
        self.assertIn("fetch-depth: 0", workflow)
        self.assertIn(
            'test "$(git rev-parse HEAD)" = "${{ github.sha }}"', workflow
        )

    def test_gates_use_the_pr_base_and_required_mutation_policy(self) -> None:
        workflow = self.workflow()
        install = (
            "go install github.com/gomutants/gomutants@" + GOMUTANTS_COMMIT
        )
        self.assertEqual(workflow.count(install), 1)
        self.assertNotIn("@latest", workflow)
        self.assertIn('git merge-base HEAD "origin/${GITHUB_BASE_REF}"', workflow)
        self.assertIn(
            'git diff --quiet "$merge_base" HEAD -- verity_abilities/wait/',
            workflow,
        )

        policy = "--workers 4 --timeout-min 4s --threshold-efficacy 100"
        self.assertEqual(workflow.count(policy), 2)
        self.assertIn(
            '--changed-since "origin/${GITHUB_BASE_REF}" ' + policy,
            workflow,
        )
        self.assertIn("--output mutation-reports/changed-code.json ./...", workflow)
        self.assertIn(
            "--output mutation-reports/wait-package.json ./verity_abilities/wait",
            workflow,
        )
        self.assertIn(
            "if: always() && steps.wait-changes.outputs.changed == 'true'",
            workflow,
        )
        self.assertNotIn("continue-on-error:", workflow)
        self.assertNotRegex(workflow, r"(?:\|\||&&)\s*true\b|\btrue\s*\|\|")

    def test_reports_are_uploaded_even_after_gate_failure(self) -> None:
        workflow = self.workflow()
        upload_start = workflow.index("- name: Upload mutation reports")
        upload = workflow[upload_start:]
        self.assertIn("if: always()", upload)
        self.assertIn("path: mutation-reports/*.json", upload)
        self.assertIn("if-no-files-found: warn", upload)
        self.assertIn("Report missing mutation output", workflow)
        self.assertIn("if: always()", workflow[workflow.index("Report missing mutation output"):])

    def test_contract_and_reproduction_documentation_are_wired(self) -> None:
        workflow = self.workflow()
        ci = CI.read_text()
        self.assertIn(CONTRACT_COMMAND, workflow)
        self.assertIn(CONTRACT_COMMAND, ci)
        self.assertTrue(DOC.is_file(), f"missing mutation guide: {DOC}")
        doc = DOC.read_text()
        for required in (
            "Go 1.26.10",
            "github.com/gomutants/gomutants@" + GOMUTANTS_COMMIT,
            '--changed-since "origin/${GITHUB_BASE_REF}"',
            "--workers 4 --timeout-min 4s --threshold-efficacy 100",
            "--output mutation-reports/changed-code.json ./...",
            "--output mutation-reports/wait-package.json ./verity_abilities/wait",
            "KILLED",
            "LIVED",
            "TIMED OUT",
            "NOT COVERED",
            "#68",
            "merged into `main`",
            "100% efficacy",
        ):
            self.assertIn(required, doc)
        self.assertNotIn("Open PR [#68]", doc)
        self.assertNotIn("is not assumed or promised to have merged", doc)
        self.assertIn("[**Mutation testing**](mutation-testing.md)", DOC_INDEX.read_text())


if __name__ == "__main__":
    unittest.main()
