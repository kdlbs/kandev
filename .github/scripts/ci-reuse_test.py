import importlib
import unittest
from pathlib import Path

reuse = importlib.import_module('ci-reuse')


class ReuseTests(unittest.TestCase):
    inputs = dict(base='base', sha='one', policy='rules', platform='linux',
                  toolchain='go1', flags='race', dependencies='sum', image='digest',
                  backend='tree1', web='tree2', fixtures='inputs')

    def test_compatible_reuse(self):
        keys = reuse.identities(self.inputs)
        changed = reuse.identities(dict(self.inputs, sha='two', web='changed'))
        self.assertEqual(keys['compile'], changed['compile'])
        self.assertNotEqual(keys['link'], changed['link'])
        self.assertNotEqual(keys['web'], changed['web'])
        for key in ('base', 'fixtures', 'toolchain', 'dependencies', 'platform', 'policy'):
            self.assertNotEqual(keys['compile'], reuse.identities(dict(self.inputs, **{key:'new'}))['compile'])
        self.assertIsNone(reuse.identities(dict(self.inputs, image='')))

    def test_node_cache_preserves_unit_command_and_only_main_writes(self):
        workflow = (Path(__file__).parents[1]/'workflows/frontend-tests.yml').read_text()
        job = workflow.split('  frontend_tests:\n')[1].split('  frontend-gate:')[0]
        self.assertIn('Restore Node compile cache',job)
        save = job.split('Save Node compile cache')[1].split('      - name:')[0]
        self.assertIn("github.event_name == 'push'",save)
        self.assertIn("github.ref == 'refs/heads/main'",save)
        self.assertIn("matrix.shard == 1",save)
        self.assertIn("pnpm --filter @kandev/web run test",job)

    def test_invalid_producer(self):
        receipt = dict(source='main', status='success', identity='same', digest='abc')
        self.assertTrue(reuse.compatible(receipt, 'same', 'abc'))
        for item in (None, {}, dict(receipt, source='fork'), dict(receipt, status='cancelled'),
                     dict(receipt, digest='bad'), dict(receipt, identity='old')):
            self.assertFalse(reuse.compatible(item, 'same', 'abc'))


if __name__ == '__main__':
    unittest.main()
