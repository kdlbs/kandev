import type { CurrencyBoundaryCase } from "./remark-math-compat-currency-boundary-cases";

const unversionedConnectorDestination = "qa/7,report]$";
const unversionedConnectorLink = `[pricing](${unversionedConnectorDestination})`;
const defectDestination = "qa1/12,defect]$";
const defectLink = `[pricing](${defectDestination})`;
const defectSuffixDestination = "qa1/12,report-def]$";
const defectSuffixLink = `[pricing](${defectSuffixDestination})`;
const shortFolderDestination = "25,src1/x/ui2]$";
const shortFolderLink = `[pricing](${shortFolderDestination})`;

export const currencyConnectorCases: CurrencyBoundaryCase[] = [
  {
    name: "an unversioned report joined with and",
    source: "Compare ($100 and $200, and $300 [pricing](qa/7,report]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [unversionedConnectorLink],
    linkUrls: [unversionedConnectorDestination],
  },
  {
    name: "an unversioned report after an emphasized or",
    source: "Compare ($100 and $200, *or* $300 [pricing](qa/7,report]$).",
    formulas: [],
    strong: [],
    emphasis: ["*or*"],
    code: [],
    links: [unversionedConnectorLink],
    linkUrls: [unversionedConnectorDestination],
  },
  {
    name: "an unversioned report separated by then",
    source: "Compare ($100 and $200, then $300 [pricing](qa/7,report]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [unversionedConnectorLink],
    linkUrls: [unversionedConnectorDestination],
  },
  {
    name: "an unversioned report after a soft line break",
    source: "Compare ($100 and $200, or\n$300 [pricing](qa/7,report]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [unversionedConnectorLink],
    linkUrls: [unversionedConnectorDestination],
  },
  {
    name: "a symbolic product following or",
    source: "Cost: ($100 and $200, or $2 [f](ab/2,xyr]$).",
    formulas: ["$2 [f](ab/2,xyr]$"],
    strong: [],
    code: [],
    links: [],
  },
  {
    name: "a symbolic product in the other endpoint following or",
    source: "Cost: ($100 and $200, or $2 [f](xyr,ab/2]$).",
    formulas: ["$2 [f](xyr,ab/2]$"],
    strong: [],
    code: [],
    links: [],
  },
  {
    name: "a versioned defect report with an internal alphabet run",
    source: "Compare ($100 and $200, or $300 [pricing](qa1/12,defect]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [defectLink],
    linkUrls: [defectDestination],
  },
  {
    name: "a versioned report with an abbreviated suffix",
    source: "Compare ($100 and $200, or $300 [pricing](qa1/12,report-def]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [defectSuffixLink],
    linkUrls: [defectSuffixDestination],
  },
  {
    name: "a versioned resource with a short intermediate folder",
    source: "Compare $100 and $200 [pricing](25,src1/x/ui2]$).",
    formulas: [],
    strong: [],
    code: [],
    links: [shortFolderLink],
    linkUrls: [shortFolderDestination],
  },
];
