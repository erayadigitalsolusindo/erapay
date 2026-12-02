import { describe, expect, it } from 'vitest';
import { lampiranHTML } from './lampiran';

const step = (no: string, ok: boolean) => ({ no, name: no, optional: false, expected: 'x', got: 'y', ok, url: 'u', request: '<b>req</b>', response: 'resp' });

describe('lampiranHTML', () => {
	it('names every sheet row it refers to and escapes evidence', () => {
		const html = lampiranHTML({ '18.5': step('18.5', false), '18.6': step('18.6', true) }, new Date(0));
		// Each row a question cites must be findable by its own number, not only inside a range.
		for (const no of ['18.1', '18.5', '18.8', '18.9', '18.10', '18.11', '18.12', '18.13', '18.14']) expect(html).toContain(no);
		expect(html).toContain('Baris 18.5 · Conflict');
		expect(html).toContain('&lt;b&gt;req&lt;/b&gt;');
		expect(html).not.toContain('<b>req</b>');
	});
});
