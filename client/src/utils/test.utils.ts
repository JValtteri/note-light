import { describe, expect, test } from '@jest/globals';
import { base64, dateAndTimeToPosix, decode64, posixToDateAndTime, posixToTime } from '../utils/utils';

describe("dateAndTimeToPosix", () => {
    test("make date", () => {
        const date = "2025-11-10";
        const time = "21:19";
        const out = 1762809540 + timezoneOffset();
        expect(dateAndTimeToPosix(date, time)).toEqual(out);
    });
});

describe("posixToDateAndTime", () => {
    test("parse to date", () => {
        const posix = 1762809540 + timezoneOffset();
        const expected = "21:19 10.11.2025";
        expect(posixToDateAndTime(posix)).toEqual(expected);
    });
});

describe("posixToTime", () => {
    test("parse to time", () => {
        const posix = 1762809540 + timezoneOffset();
        const expected = "21:19";
        expect(posixToTime(posix)).toEqual(expected);
    });
});

describe("base64", () => {
    test("encode text", () => {
        expect(base64("ABC")).toEqual("QUJD");
    });
    test("encode utf-8 text", () => {
        expect(base64("ä")).toEqual("w6Q=");
    });
});

describe("decode64", () => {
    test("decode text", () => {
        expect(decode64("QUJD")).toEqual("ABC");
    });
    test("round-trip utf-8 text", () => {
        expect(decode64(base64("Äö"))).toEqual("Äö");
    });
});

function timezoneOffset(): number {
    const now = new Date();
    const timezoneOffsetMinutes = now.getTimezoneOffset();
    const timezoneOffsetSeconds = timezoneOffsetMinutes*60;
    return timezoneOffsetSeconds;
}
