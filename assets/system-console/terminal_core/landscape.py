"""Draw the Trinity ridge observatory in logical pixels. No clock or animation loop."""

# Zenith, horizon, sun, lit snow, far slope, middle, shadow, pine, ground, star.
SKY = {
    'blue': ('0d1227', '62528d', 'ffc691', 'fe9987', '94558a', '553e7a', '292d5e',
             '171e41', '0b1128', 'b1e2fa'),
    'black': ('0d161e', '3d7077', 'ffe3a2', 'c0d8b2', '54888b', '315c69', '203d4d',
              '142734', '09141e', 'caf4e9'),
    'white': ('94c7d7', 'f6e3cd', 'fffcdf', 'fff4e2', 'a6acbb', '7c92ad', '50688a',
              '364964', '24374b', 'ffffff'),
}


def artwork(theme):
    """Fixed 1280 × 800 drawing. Only internal palette values enter the markup."""
    zenith, horizon, sun, light, far, middle, near, pine, soil, star = SKY[theme]
    pieces = []
    add = pieces.append

    def path(fill, data):
        add('<path fill="#%s" d="%s"/>' % (fill, data))

    def line(color, width, data, opacity=1):
        add('<path fill="none" stroke="#%s" stroke-width="%s" opacity="%s" d="%s"/>'
            % (color, width, opacity, data))

    def dot(x, y, r, color, opacity=1):
        add('<circle cx="%d" cy="%d" r="%s" fill="#%s" opacity="%s"/>'
            % (x, y, r, color, opacity))

    add('<defs><linearGradient id="dusk" x2="0" y2="1">'
        '<stop stop-color="#%s"/><stop offset=".48" stop-color="#%s"/>'
        '<stop offset=".74" stop-color="#%s"/></linearGradient></defs>' %
        (zenith, horizon, light))
    add('<rect width="1280" height="800" fill="url(#dusk)"/>')

    def sequence():
        value = 961
        while True:
            value = (1664525 * value + 1013904223) % 4294967296
            yield value // 256

    points = sequence()

    def number(bound):
        return next(points) % bound

    for _ in range(212):
        x, y = number(1280), number(337)
        dot(x, y, (0.6, 0.8, 1.1)[number(3)], star, (0.3, 0.5, 0.9)[number(3)])
    for x, y in ((67, 265), (345, 152), (697, 240), (893, 193), (1174, 62), (1226, 237)):
        line(star, 1, 'M%d %dh7M%d %dv7' % (x - 3, y, x, y - 3), 0.8)
    for i in range(60):
        x = number(1280)
        y = 20 + number(75) + (1280 - x) // 6
        dot(x, y, 0.5, star, 0.55)
    # Two narrow meteor tracks and the illuminated limb above the ridge.
    line(star, 1, 'M838 97l-76 37M1241 135l-51 26', 0.62)
    dot(762, 134, 1.6, star)
    dot(1190, 161, 1.4, star)
    dot(1068, 346, 121, sun, 0.06)
    dot(1068, 346, 101, sun, 0.1)
    dot(1068, 346, 84, sun)
    for y, width in ((319, 34), (332, 54), (358, 93), (368, 63), (398, 144)):
        line(horizon, 2, 'M986 %dh%d' % (y, width), 0.55)
    # Horizontal wisps are deliberately sparse over the lit disc.
    for _ in range(29):
        x, y = number(1280), 311 + number(131)
        line(sun, 1 + number(3), 'M%d %dh%d' % (x, y, 24 + number(110)), 0.33)

    def ridge(color, points, detail):
        # Subdivide the slopes, keeping the main peaks on the illustration grid.
        data = ['M0 %d' % points[0][1]]
        last, base = points[0]
        for right, summit in points[1:]:
            for x in range(last + 4, right, 4):
                rise = (summit - base) * (x - last) // (right - last)
                data.append('L%d %d' % (x, base + rise + number(2 * detail + 1) - detail))
            data.append('L%d %d' % (right, summit))
            last, base = right, summit
        path(color, ''.join(data) + 'V800H0Z')

    ridge(light, [(0, 405), (90, 358), (145, 380), (267, 337), (440, 393),
                  (611, 355), (699, 385), (772, 333), (833, 373), (893, 345),
                  (947, 389), (969, 372), (1006, 401), (1029, 383), (1065, 401),
                  (1099, 364), (1126, 381), (1162, 329), (1211, 366), (1280, 343)], 3)
    path(far, 'M0 403L79 370 143 408 240 332 289 387 342 352 396 414 477 388 '
         '552 446 625 351 691 418 767 346 841 388 872 349 900 372 917 353 '
         '941 393 965 375 1002 414 1037 393 1066 413 1090 383 1104 391 '
         '1163 334 1188 369 1202 356 1280 409V800H0Z')
    path(light, 'M837 393L872 349 900 372 878 364 881 378 867 367Z'
         'M998 418L1037 393 1066 413 1038 403 1035 414 1030 406Z'
         'M1104 391L1163 334 1188 369 1169 353 1172 368 1157 352 1146 373 1142 368Z')
    path(middle, 'M29 423L79 370 69 394 79 390 63 417Z'
         'M134 421L240 332 224 363 213 365 207 382 196 386 212 395Z'
         'M481 404L625 351 608 388 609 373 593 405 584 369Z'
         'M686 447L767 346 758 378 766 375 761 394 729 420Z'
         'M1090 419L1163 334 1150 364 1138 379 1136 395 1118 392Z')
    path(light, 'M79 370L118 396 85 381 83 391 71 382Z'
         'M169 390L240 332 261 355 237 344 234 353 222 351Z'
         'M717 391L767 346 813 371 774 358 770 369 763 358Z')
    path(middle, 'M0 451L105 402 180 457 271 384 325 429 378 416 432 437 482 415 '
         '573 482 663 449 728 403 766 427 805 384 826 396 845 384 871 409 '
         '883 400 939 438 964 429 1001 452 1041 462 1086 484 1164 406 1189 428 '
         '1244 342 1280 370V800H0Z')
    path(near, 'M845 384L871 409 883 400 939 438 964 429 1001 452 1076 486 '
         '997 472 964 444 956 454 887 421 901 442 858 422Z'
         'M1128 456L1164 406 1189 428 1244 342 1280 370V467L1249 369 '
         '1228 426 1216 425 1201 461 1163 423Z')
    path(light, 'M770 431L805 384 826 396 845 384 864 403 844 394 832 409 803 394Z'
         'M1196 420L1244 342 1265 358 1242 355 1225 393 1222 387Z')
    path(near, 'M0 477L105 402 79 433 82 439 51 459Z'
         'M160 470L271 384 290 405 266 396 243 434 231 430 214 452Z'
         'M605 481L728 403 692 450 661 460Z'
         'M782 469L845 384 843 403 827 418 825 432Z')
    ridge(near, [(0, 465), (77, 443), (166, 491), (223, 475), (308, 513),
                 (407, 464), (531, 495), (638, 524), (720, 490), (803, 508),
                 (866, 476), (948, 516), (1020, 488), (1085, 510), (1166, 462),
                 (1201, 475), (1280, 408)], 4)
    # Observatory and receiver silhouettes against a narrow band of valley haze.
    path(pine, 'M0 513L132 557 256 529 428 559 620 541 746 573 815 562 920 600 '
         '1000 580 1078 560 1130 543 1200 528 1280 480V800H0Z')
    path(soil, 'M0 554L88 580 146 620 268 590 374 631 541 614 718 677 832 701 '
         '942 661 1026 623 1059 591 1115 572 1160 568 1197 547 1280 523V800H0Z')

    def tree(x, y, h, color):
        w = max(3, h // 5)
        path(color, 'M%d %dl-%d %dh%d l-%d %dh%d l-%d %dh%d l-%d -%dh%d '
             'l-%d -%dh%dZ' % (x, y - h, w // 2, h // 3, w // 3, w // 2,
                                h // 3, w // 3, w // 2, h // 3 + 3, 2 * (w - w // 3),
                                w // 2, h // 3 + 3, w // 3, w // 2, h // 3, w // 3))

    def forest(points, size, spacing, ink):
        last, base = points[0]
        for right, summit in points[1:]:
            for x in range(last, right, spacing):
                y = base + (summit - base) * (x - last) // (right - last)
                tree(x, y + 4, 8 + number(size), ink)
            last, base = right, summit

    forest([(0, 513), (132, 557), (256, 529), (428, 559), (620, 541), (746, 573),
            (815, 562), (920, 600), (1000, 580), (1050, 567)], 20, 5, pine)
    forest([(1193, 531), (1280, 480)], 26, 5, pine)
    forest([(0, 554), (88, 580), (146, 620), (268, 590), (374, 631), (541, 614),
            (718, 677), (832, 701), (942, 661), (1026, 623)], 65, 7, soil)
    forest([(1197, 547), (1280, 523)], 56, 7, soil)
    for x, y, h in ((914, 684, 77), (920, 684, 99), (962, 664, 58),
                    (1214, 552, 39), (1257, 552, 117), (1278, 552, 148)):
        tree(x, y, h, soil)
    # Antenna, dish, feed, bracing, equipment building and three lit windows.
    line(soil, 2, 'M1074 595V488M1064 513H1084M1069 501H1079M1074 526L1054 592M1074 526L1093 589')
    dot(1074, 487, 9, light, 0.2)
    dot(1074, 487, 2.5, light)
    path(soil, 'M1091 587V551H1131V576H1160V592Z')
    path(soil, 'M1135 569L1154 514 1162 512 1176 569Z')
    path(pine, 'M1147 558L1157 528 1166 558Z')
    line(soil, 2, 'M1106 482L1126 464 1198 521M1126 464L1150 521')
    path(soil, 'M1104 478L1203 519 1197 524 1182 529 1164 531 1147 528 '
         '1131 520 1118 509 1108 493Z')
    line(light, 1.5, 'M1104 478L1203 519')
    dot(1126, 464, 3, soil)
    line(pine, 1, 'M1119 499L1195 521M1148 497L1157 528M1172 507L1166 526')
    line(soil, 2, 'M1087 551H1137M1103 547H1110M1118 554V540M1094 564H1132')
    for x in (1097, 1106, 1115):
        path(sun, 'M%d 557h5v4h-5Z' % x)
    return ''.join(pieces)


def landscape(theme, width, height):
    scale = max(width / 1280.0, height / 800.0)
    # Preserve the aspect of the sun and receiver. Anchor the vista on the right.
    return ('<g stroke="none" transform="translate(%.4f %.4f) scale(%.6f)">%s</g>' %
            ((width - 1280 * scale) * 0.835, (height - 800 * scale) * 0.45,
             scale, artwork(theme)))


def wallpaper_svg(theme='blue'):
    """A standalone 1280 by 800 copy of the artwork, without any session data."""
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1280 800" '
            'width="1280" height="800">\n<title>Trinity ridge observatory</title>\n'
            + artwork(theme).replace('/>', '/>\n') + '</svg>\n')


if __name__ == '__main__':
    print(wallpaper_svg(), end='')
