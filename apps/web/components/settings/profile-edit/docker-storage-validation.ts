export type DockerStorageValues = {
  dockerMemoryLimit: string;
  dockerTmpSize: string;
  dockerLogMaxSize: string;
  dockerLogMaxFiles: string;
};

/** The byte-size grammar of docker/go-units, which the backend and daemon parse with. */
const BYTE_SIZE = /^(\d+(\.\d*)?|\.\d+) ?(b|[kmgtp](i?b)?)?$/i;
const FILE_COUNT = /^\+?\d+$/;

function invalid(raw: string, pattern: RegExp): boolean {
  const value = raw.trim();
  if (!value) return false;
  return !pattern.test(value) || !(Number.parseFloat(value) > 0);
}

export function dockerStorageFieldErrors(values: DockerStorageValues) {
  return {
    dockerMemoryLimit: invalid(values.dockerMemoryLimit, BYTE_SIZE),
    dockerTmpSize: invalid(values.dockerTmpSize, BYTE_SIZE),
    dockerLogMaxSize: invalid(values.dockerLogMaxSize, BYTE_SIZE),
    dockerLogMaxFiles: invalid(values.dockerLogMaxFiles, FILE_COUNT),
  };
}

export function hasDockerStorageError(values: DockerStorageValues): boolean {
  return Object.values(dockerStorageFieldErrors(values)).some(Boolean);
}
