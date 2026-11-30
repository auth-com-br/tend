// CodeHighlighter colours the desktop's file editor (Editor.qml) as it is
// typed: a QSyntaxHighlighter on the TextEdit's document, which asks Go's
// highlighter (explorer.HighlightLine) for each line it colours — the same
// tokens the read-only view and the TUI's preview draw, from one lexer.
// Qt keeps each line's state (inside a block comment, a raw string) and
// colours the lines below again only when a line's state changes, so an
// edit costs a line, not the file.
#ifndef TEND_QTTERM_HIGHLIGHTER_H
#define TEND_QTTERM_HIGHLIGHTER_H

#include <QColor>
#include <QObject>
#include <QPointer>
#include <QSyntaxHighlighter>
#include <QString>
#include <QTextCharFormat>
#include <QtQuick/QQuickTextDocument>

class CodeSyntax : public QSyntaxHighlighter {
public:
	explicit CodeSyntax(QObject *parent) : QSyntaxHighlighter(parent) {}
	QString path;
	QTextCharFormat formats[6];

protected:
	void highlightBlock(const QString &text) override;
};

class CodeHighlighter : public QObject {
	Q_OBJECT
	Q_PROPERTY(QQuickTextDocument *document READ document WRITE setDocument NOTIFY documentChanged)
	// path is the file's: its name says the language.
	Q_PROPERTY(QString path READ path WRITE setPath NOTIFY pathChanged)
	Q_PROPERTY(QColor keyword READ keyword WRITE setKeyword NOTIFY coloursChanged)
	Q_PROPERTY(QColor string READ string WRITE setString NOTIFY coloursChanged)
	Q_PROPERTY(QColor comment READ comment WRITE setComment NOTIFY coloursChanged)
	Q_PROPERTY(QColor number READ number WRITE setNumber NOTIFY coloursChanged)
	Q_PROPERTY(QColor heading READ heading WRITE setHeading NOTIFY coloursChanged)

public:
	explicit CodeHighlighter(QObject *parent = nullptr);
	QQuickTextDocument *document() const { return m_document; }
	void setDocument(QQuickTextDocument *d);
	QString path() const { return m_syntax->path; }
	void setPath(const QString &p);
	QColor keyword() const { return colour(1); }
	QColor string() const { return colour(2); }
	QColor comment() const { return colour(3); }
	QColor number() const { return colour(4); }
	QColor heading() const { return colour(5); }
	void setKeyword(const QColor &c) { setColour(1, c); }
	void setString(const QColor &c) { setColour(2, c); }
	void setComment(const QColor &c) { setColour(3, c); }
	void setNumber(const QColor &c) { setColour(4, c); }
	void setHeading(const QColor &c) { setColour(5, c); }

	// rawText is the document's text as the file should hold it. TextEdit's
	// text property is QTextDocument::toPlainText, which turns every
	// non-breaking space into a plain one: a file saved from it would lose
	// them without anybody typing anything. The raw text keeps them; only
	// the paragraph separators Qt puts between lines are made newlines.
	Q_INVOKABLE QString rawText() const;

signals:
	void documentChanged();
	void pathChanged();
	void coloursChanged();

private:
	QColor colour(int k) const { return m_syntax->formats[k].foreground().color(); }
	void setColour(int k, const QColor &c);
	QPointer<QQuickTextDocument> m_document;
	CodeSyntax *m_syntax;
};

#endif
