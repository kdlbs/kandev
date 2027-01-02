import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  FilePicker,
  MAX_IMPORT_BYTES,
  resolveAcceptedExtensions,
  sanitizeImportFilename,
} from "./recipe-file-picker";

const FILE_INPUT_TEST_ID = "recipe-file-picker-input";

const responsiveState = vi.hoisted(() => ({ isMobile: false, isFinePointer: true }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => responsiveState,
}));

afterEach(() => {
  cleanup();
  responsiveState.isMobile = false;
  responsiveState.isFinePointer = true;
});

function makeFile(name: string, content: string, type = "text/plain"): File {
  const file = new File([content], name, { type });
  if (typeof file.text !== "function") {
    Object.defineProperty(file, "text", {
      value: () => Promise.resolve(content),
    });
  }
  return file;
}

describe("recipe FilePicker helpers", () => {
  it("restricts accept to the hard allowlist", () => {
    expect(resolveAcceptedExtensions()).toEqual([".csv", ".json", ".txt", ".md"]);
    expect(resolveAcceptedExtensions([".CSV", ".html", ".exe", ".csv", ".md"])).toEqual([
      ".csv",
      ".md",
    ]);
    expect(resolveAcceptedExtensions([".html", ".exe"])).toEqual([]);
  });

  it("sanitizes filenames by stripping paths, control chars, and bidi overrides", () => {
    expect(sanitizeImportFilename("C:\\Users\\alice\\budget.csv")).toBe("budget.csv");
    expect(sanitizeImportFilename("../../etc/notes\u202e.txt")).toBe("notes.txt");
    expect(sanitizeImportFilename("\u0000\u200b  ..  ")).toBe("file");
    expect(sanitizeImportFilename("a".repeat(250) + ".csv").length).toBeLessThanOrEqual(200);
  });
});

describe("recipe FilePicker", () => {
  it("opens the hidden file input only when the user clicks the button", () => {
    const onFile = vi.fn();
    render(<FilePicker label="Import CSV" onFile={onFile} />);

    const input = screen.getByTestId(FILE_INPUT_TEST_ID) as HTMLInputElement;
    const clickSpy = vi.spyOn(input, "click");
    expect(input.getAttribute("accept")).toBe(".csv,.json,.txt,.md");
    expect(clickSpy).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Import CSV" }));
    expect(clickSpy).toHaveBeenCalledTimes(1);
  });

  it("imports valid text content as a plain object and resets the input for re-import", async () => {
    const onFile = vi.fn();
    const onError = vi.fn();
    render(<FilePicker label="Import CSV" accept={[".csv"]} onFile={onFile} onError={onError} />);

    const input = screen.getByTestId(FILE_INPUT_TEST_ID) as HTMLInputElement;
    const csv = "date,category,amount\n2027-01-02,Food,24.50";
    const file = makeFile("/tmp/jan\\expenses.csv", csv, "text/csv");

    fireEvent.change(input, { target: { files: [file] } });

    await waitFor(() => {
      expect(onFile).toHaveBeenCalledWith({
        name: "expenses.csv",
        text: csv,
        size: file.size,
      });
    });
    expect(onError).not.toHaveBeenCalled();
    expect(onFile.mock.calls[0]?.[0]).not.toBeInstanceOf(File);
    expect(input.value).toBe("");
  });

  it("rejects disallowed file extensions without calling file.text", async () => {
    const onFile = vi.fn();
    const onError = vi.fn();
    render(
      <FilePicker label="Import" accept={[".csv", ".json"]} onFile={onFile} onError={onError} />,
    );

    const input = screen.getByTestId(FILE_INPUT_TEST_ID) as HTMLInputElement;
    const bad = makeFile("payload.html", "<script>alert(1)</script>", "text/html");
    const textSpy = vi.spyOn(bad, "text");

    fireEvent.change(input, { target: { files: [bad] } });

    await waitFor(() => {
      expect(onError).toHaveBeenCalledTimes(1);
    });
    expect(onError.mock.calls[0]?.[0]).toMatch(/CSV, JSON, TXT, or MD/i);
    expect(textSpy).not.toHaveBeenCalled();
    expect(onFile).not.toHaveBeenCalled();
  });

  it("rejects files over 256 KiB without calling file.text", async () => {
    const onFile = vi.fn();
    render(<FilePicker label="Import" onFile={onFile} />);

    const input = screen.getByTestId(FILE_INPUT_TEST_ID) as HTMLInputElement;
    const oversized = makeFile("big.csv", "a".repeat(MAX_IMPORT_BYTES + 1), "text/csv");
    const textSpy = vi.spyOn(oversized, "text");

    fireEvent.change(input, { target: { files: [oversized] } });

    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toMatch(/256 KB/i);
    });
    expect(textSpy).not.toHaveBeenCalled();
    expect(onFile).not.toHaveBeenCalled();
  });

  it("clears inline error after a valid file is imported", async () => {
    const onFile = vi.fn();
    render(<FilePicker label="Import" onFile={onFile} />);

    const input = screen.getByTestId(FILE_INPUT_TEST_ID) as HTMLInputElement;
    fireEvent.change(input, { target: { files: [makeFile("bad.exe", "nope")] } });
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeTruthy();
    });

    fireEvent.change(input, { target: { files: [makeFile("notes.md", "# Hello")] } });
    await waitFor(() => {
      expect(onFile).toHaveBeenCalledWith({ name: "notes.md", text: "# Hello", size: 7 });
    });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("disables the button when no allowed extensions remain or disabled is true", () => {
    const { rerender } = render(
      <FilePicker label="Import" accept={[".html" as ".csv"]} onFile={vi.fn()} />,
    );
    expect(screen.getByRole("button", { name: "Import" }).hasAttribute("disabled")).toBe(true);

    rerender(<FilePicker label="Import" disabled onFile={vi.fn()} />);
    expect(screen.getByRole("button", { name: "Import" }).hasAttribute("disabled")).toBe(true);
  });

  it("uses 44px touch target class when touch targets are enabled", () => {
    responsiveState.isMobile = true;
    responsiveState.isFinePointer = false;
    render(<FilePicker label="Import file" onFile={vi.fn()} />);
    expect(screen.getByRole("button", { name: "Import file" }).className).toContain("min-h-11");
  });
});
