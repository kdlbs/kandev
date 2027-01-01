# MCP import review follow-up

The test now requires `workflow 1 step 0: invalid completion_conditions` along with the validation code and zero writes.

A temporary Go overlay removed the first workflow's name. That fixture still returned a validation error and saved nothing, but the new message assertion failed for the unrelated error. The original fixture then passed alongside the full focused Go command in the work order.

- Mutation log SHA-256 `7317bd72ba71b05802cdeb34f684ab7810ef99ffaf98783ffbe53ebe2f5d5d66`
- Passing log SHA-256 `74542c38551527171d7f134ac980935c4ea485952e2fc6662790f7123596e19b`
