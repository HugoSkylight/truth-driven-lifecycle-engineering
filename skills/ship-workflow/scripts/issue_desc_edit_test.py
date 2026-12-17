import importlib.util
import json
import unittest
from pathlib import Path

_spec = importlib.util.spec_from_file_location(
    "issue_desc_edit", Path(__file__).with_name("issue-desc-edit.py")
)
mod = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(mod)


class FakeGitLab:
    """Serves the live description; PUT stores it, like the Issues API."""

    def __init__(self, description, echo=None):
        self.description = description
        self.echo = echo
        self.puts = 0

    def __call__(self, args, stdin):
        if "PUT" in args:
            self.puts += 1
            self.description = json.loads(stdin)["description"]
            return json.dumps({"description": self.echo or self.description})
        return json.dumps({"description": self.description})


class EditTest(unittest.TestCase):
    def test_keeps_concurrent_edit_made_after_caller_last_read(self):
        live = "- [x] X-10 (note 1)\n- [ ] H5\n"
        api = FakeGitLab(live)
        mod.edit("1001", 1620, "- [ ] H5", "- [x] H5", run=api)
        self.assertEqual(api.description, "- [x] X-10 (note 1)\n- [x] H5\n")

    def test_refuses_missing_or_ambiguous_fragment_without_writing(self):
        for live in ("- [x] H5\n", "- [ ] H5\n- [ ] H5\n"):
            api = FakeGitLab(live)
            with self.assertRaises(ValueError):
                mod.edit("1001", 1620, "- [ ] H5", "- [x] H5", run=api)
            self.assertEqual(api.puts, 0)

    def test_read_back_mismatch_fails(self):
        api = FakeGitLab("- [ ] H5\n", echo="- [ ] H5\n")
        with self.assertRaises(ValueError):
            mod.edit("1001", 1620, "- [ ] H5", "- [x] H5", run=api)


if __name__ == "__main__":
    unittest.main()
