import { describe, expect, it } from 'vitest';
import { postSignInPath, signInURL } from './auth-navigation.js';

describe('sign-in navigation', () => {
	it('keeps a deep link with its filters', () => {
		const url = new URL('https://peloton.test/records?member=maya&exclude_downhills=true');
		const signIn = new URL(signInURL(url), url);
		expect(signIn.pathname).toBe('/login');
		expect(postSignInPath(signIn.searchParams)).toBe(url.pathname + url.search);
	});

	it('accepts old links and prefers the current parameter', () => {
		expect(postSignInPath(new URLSearchParams('redirect=%2Fshared%2Fexample'))).toBe(
			'/shared/example'
		);
		expect(postSignInPath(new URLSearchParams('next=%2Fa&redirect=%2Fb'))).toBe('/a');
		expect(postSignInPath(new URLSearchParams())).toBe('/');
	});

	it.each([
		'https://elsewhere.test',
		'//elsewhere.test',
		'/\\elsewhere.test',
		'/\t/elsewhere.test',
		'/\x7f'
	])('rejects invalid destinations (%j)', (path) =>
		expect(postSignInPath(new URLSearchParams({ next: path }))).toBe('/')
	);
});
