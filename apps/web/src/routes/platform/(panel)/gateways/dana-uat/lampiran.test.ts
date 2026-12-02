import { describe, expect, it } from 'vitest';
import { lampiranHTML } from './lampiran';

const step = (no: string, ok: boolean) => ({ no, name: no, optional: false, expected: 'x', got: 'y', ok, url: 'u', request: '<b>req</b>', response: 'resp' });

describe('lampiranHTML', () => {
	it('asks only about filled rows and escapes evidence', () => {
		const html = lampiranHTML({ '18.2': step('18.2', true), '18.6': step('18.6', true) }, new Date(0));
		expect(html).toContain('Baris 18.2 · Unauthorized Signature');
		expect(html).toContain('Baris 18.17 (Payment Notification, wajib)');
		// Grey rows are not filled in the sheet, so no question or general-scenario entry names them.
		for (const no of ['Baris 18.1 ', 'Baris 18.5', 'Baris 18.22', '18.8, 18.9 (']) expect(html).not.toContain(no);
		expect(html).toContain('&lt;b&gt;req&lt;/b&gt;');
		expect(html).not.toContain('<b>req</b>');
	});
});
