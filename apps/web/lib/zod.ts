import { config, z } from "zod";

// zod tries whether it may generate code as soon as it builds a form's schema.
// Our Content-Security-Policy says no, and the browser reports each try as a
// violation. Every schema gets zod from here, so it never tries.
config({ jitless: true });

export { z };
