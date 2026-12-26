import importlib
import unittest
from pathlib import Path
import tempfile

deps = importlib.import_module('ci-dependencies')


class Dependencies(unittest.TestCase):
    def test_go_overlay(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root/'go.mod').write_text('module example.test/fixture\n\ngo 1.22\n')
            for name in ('leaf','caller','other'):
                (root/name).mkdir()
                (root/name/'file.go').write_text('package '+name+'\n')
            old = root/'old'
            old.write_text('package caller\nimport _ "example.test/fixture/leaf"\n')
            overlay = root/'overlay.json'
            import json
            overlay.write_text(json.dumps({'Replace': {str(root/'caller/file.go'):str(old)}}))
            graphs = deps.inventories(root,overlay)
            self.assertEqual(deps.affected(graphs, ['leaf/file.go'],root),
                             ['example.test/fixture/caller','example.test/fixture/leaf'])

    def test_reverse_closure(self):
        old = [{'ImportPath': 'a', 'Dir': '/app/a', 'EmbedFiles': ['data']},
               {'ImportPath': 'b', 'Dir': '/app/b', 'XTestImports': ['a']},
               {'ImportPath': 'c', 'Dir': '/app/c', 'Imports': ['b']}]
        new = [dict(old[0]), dict(old[1], XTestImports=[]), old[2]]
        graphs = {'linux': [old, new], 'windows': [new, new]}
        self.assertEqual(deps.affected(graphs, ['a/data'], '/app'), ['a', 'b', 'c'])
        self.assertIsNone(deps.affected({'linux': [old, new]}, ['a/data'], '/app'))
        self.assertIsNone(deps.affected(graphs, ['unknown.go'], '/app'))


if __name__ == '__main__':
    unittest.main()
