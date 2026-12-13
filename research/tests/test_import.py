import unittest
from pathlib import Path


class ReferenceImportTest(unittest.TestCase):
    def test_imports_checked_out_reference(self):
        import reference

        expected = Path(__file__).resolve().parents[1] / "reference" / "__init__.py"
        self.assertEqual(Path(reference.__file__).resolve(), expected)
