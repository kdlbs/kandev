"""Child environment for tests that own a temporary Git repository."""

import os


def git_fixture_env() -> dict[str, str]:
    # A hook's GIT_DIR can redirect even git init outside the fixture.
    env = {key: value for key, value in os.environ.items() if not key.upper().startswith("GIT_")}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
    return env
